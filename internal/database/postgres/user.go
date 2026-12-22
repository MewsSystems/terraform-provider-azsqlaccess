// Copyright (c) Mews Systems
// SPDX-License-Identifier: MPL-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	database "github.com/mews/terraform-provider-azsqlaccess/internal/database"
)

// quoteIdentifier wraps a PostgreSQL identifier in double-quotes and escapes
// embedded double-quotes by doubling them. This is the PostgreSQL equivalent
// of MSSQL's quoteName() — use for all DDL identifiers (role names, schema names).
// Never use for values; those go through $1 parameterisation.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (c *Connector) CreateUser(ctx context.Context, user *database.User) error {
	// Obtain the system database pool lazily — pgaadauth_create_principal only
	// exists in the "postgres" system database. The pool is cached by the Factory
	// so subsequent CreateUser calls on the same server reuse it; do not close it.
	sysPool, err := c.newSysPool()
	if err != nil {
		return fmt.Errorf("opening system database connection: %w", err)
	}

	// Pre-flight: verify that Microsoft Entra authentication is enabled on this
	// server (i.e. pgaadauth_create_principal exists in the postgres db).
	// Without this check the failure is SQLSTATE 42883 ("function does not
	// exist"), which is opaque.
	if err := checkPgaadauthExtension(ctx, sysPool); err != nil {
		return err
	}

	// pgaadauth_create_principal must be called against the "postgres" system
	// database — the function does not exist in user databases. PostgreSQL roles
	// are server-level, so the created role is immediately available in all
	// databases on the server.
	//
	// Two variants:
	//
	//   pgaadauth_create_principal(name, isAdmin, isMfa)
	//     Used for type=user. The UPN is globally unique in Entra so no OID is
	//     needed for disambiguation.
	//
	//   pgaadauth_create_principal_with_oid(name, objectId, objectType, isAdmin, isMfa)
	//     Used for type=group and type=service_principal. Display names are NOT
	//     unique in Entra (e.g. two groups called "db.reader"). The OID
	//     guarantees we bind the role to the correct principal. objectType maps:
	//       group              → 'group'
	//       service_principal  → 'service'
	//
	// Parameters: isAdmin=false (no superuser), isMfa=false (no MFA enforcement).
	//
	// A principal created moments ago may not have replicated in Entra yet, so
	// the call is retried while the server reports its OID as not found.
	if err := withPrincipalPropagationRetry(ctx, func() error {
		switch user.Type {
		case "user":
			if _, err := sysPool.Exec(ctx,
				"SELECT pgaadauth_create_principal($1, false, false)",
				user.Name,
			); err != nil {
				return fmt.Errorf("pgaadauth_create_principal: %w", err)
			}
		case "group":
			if _, err := sysPool.Exec(ctx,
				"SELECT pgaadauth_create_principal_with_oid($1, $2, 'group', false, false)",
				user.Name, user.ObjectID,
			); err != nil {
				return fmt.Errorf("pgaadauth_create_principal_with_oid: %w", err)
			}
		case "service_principal":
			if _, err := sysPool.Exec(ctx,
				"SELECT pgaadauth_create_principal_with_oid($1, $2, 'service', false, false)",
				user.Name, user.ObjectID,
			); err != nil {
				return fmt.Errorf("pgaadauth_create_principal_with_oid: %w", err)
			}
		default:
			return fmt.Errorf("unknown principal type %q: must be user, group, or service_principal", user.Type)
		}
		return nil
	}); isRoleExists(err) {
		// Roles are server-level, so one can outlive the database, and the state,
		// of the resource that created it.
		if err := checkExistingPrincipal(ctx, sysPool, user); err != nil {
			return err
		}
		if user.DefaultSchema == "" || user.DefaultSchema == "public" {
			stmt := fmt.Sprintf("ALTER ROLE %s RESET search_path", quoteIdentifier(user.Name))
			if _, err := c.pool.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("ALTER ROLE RESET search_path: %w", err)
			}
		}
	} else if err != nil {
		return err
	}

	// search_path is the PostgreSQL equivalent of MSSQL's DEFAULT_SCHEMA.
	// Only set it if the caller specified a non-default schema.
	if user.DefaultSchema != "" && user.DefaultSchema != "public" {
		stmt := fmt.Sprintf(
			"ALTER ROLE %s SET search_path TO %s",
			quoteIdentifier(user.Name), quoteIdentifier(user.DefaultSchema),
		)
		if _, err := c.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ALTER ROLE SET search_path: %w", err)
		}
	}

	if err := readUserInto(ctx, c.pool, user); err != nil {
		return err
	}
	// Normalise: a role without a search_path setting uses PostgreSQL's engine
	// default, "public" — store that so state is always concrete. This mirrors
	// MSSQL's behaviour where readUserInto always returns "dbo".
	if user.DefaultSchema == "" {
		user.DefaultSchema = "public"
	}
	return nil
}

func (c *Connector) GetUser(ctx context.Context, name string) (*database.User, error) {
	// A miss below only means "deleted" once pg_roles is known to be readable.
	err := c.CheckReadAccess(ctx, database.ReadScopeUser)
	if isDatabaseMissing(err) {
		// The role itself is server-level and outlives its database; the
		// provider only forgets it.
		return nil, nil // database dropped outside Terraform — caller will RemoveResource
	}
	if err != nil {
		return nil, err
	}

	u := &database.User{Name: name}
	err = readUserInto(ctx, c.pool, u)
	if errors.Is(err, pgx.ErrNoRows) || isDatabaseMissing(err) {
		return nil, nil // resource gone outside Terraform — caller will RemoveResource
	}
	if err != nil {
		return nil, err
	}
	// Normalise: a role without a search_path setting uses "public", so drift
	// detection is stable and import produces a valid initial state.
	if u.DefaultSchema == "" {
		u.DefaultSchema = "public"
	}
	return u, nil
}

func (c *Connector) UpdateUser(ctx context.Context, user *database.User) error {
	var stmt string
	if user.DefaultSchema == "" {
		// Empty means "revert to engine default". Using SET search_path TO ''
		// would set a literally empty search path, breaking all unqualified
		// queries. RESET is the correct SQL to restore the role's default.
		stmt = fmt.Sprintf("ALTER ROLE %s RESET search_path", quoteIdentifier(user.Name))
	} else {
		stmt = fmt.Sprintf(
			"ALTER ROLE %s SET search_path TO %s",
			quoteIdentifier(user.Name), quoteIdentifier(user.DefaultSchema),
		)
	}
	if _, err := c.pool.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("ALTER ROLE search_path: %w", err)
	}
	return readUserInto(ctx, c.pool, user)
}

func (c *Connector) DeleteUser(ctx context.Context, name string) error {
	return withRetry(ctx, func() error {
		_, err := c.pool.Exec(ctx, fmt.Sprintf("DROP ROLE IF EXISTS %s", quoteIdentifier(name)))
		if isDatabaseMissing(err) {
			return nil
		}
		return err
	})
}

// pgaadauthPrincipalTypes maps the resource's type to pgaadauth's objectType.
var pgaadauthPrincipalTypes = map[string]string{
	"user":              "user",
	"group":             "group",
	"service_principal": "service",
}

// checkExistingPrincipal returns nil only when the existing role user.Name is
// bound to the same Microsoft Entra principal the resource declares, so taking
// it over hands no identity's role to another.
//
// The columns are aliased by position, in the order pgaadauth_list_principals
// is documented to return them (rolename, principalType, objectId, tenantId,
// isMfa, isAdmin), because the server rejects the documented name "rolename"
// (SQLSTATE 42703). The casts accept either an integer or a boolean flag.
func checkExistingPrincipal(ctx context.Context, sysPool pgxConn, user *database.User) error {
	var (
		principalType, objectID *string
		isAdmin                 *int32
	)
	err := sysPool.QueryRow(ctx,
		"SELECT principal_type::text, object_id::text, is_admin::int "+
			"FROM pg_catalog.pgaadauth_list_principals(false) "+
			"AS p(role_name, principal_type, object_id, tenant_id, is_mfa, is_admin) WHERE role_name = $1",
		user.Name,
	).Scan(&principalType, &objectID, &isAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("role %q already exists on the server and is not bound to a Microsoft Entra principal: drop or rename it", user.Name)
	}
	if err != nil {
		return fmt.Errorf("role %q already exists on the server; reading its Microsoft Entra binding with pgaadauth_list_principals: %w", user.Name, err)
	}

	gotType, gotOID := deref(principalType), deref(objectID)
	wantType := pgaadauthPrincipalTypes[user.Type]
	switch {
	case isAdmin != nil && *isAdmin != 0:
		return fmt.Errorf("role %q already exists on the server and is a Microsoft Entra administrator, which this provider never creates: remove the administrator or drop the role", user.Name)
	case gotType != wantType:
		return fmt.Errorf("role %q already exists on the server, bound to a Microsoft Entra %s (object ID %s), not a %s: drop or rename it", user.Name, gotType, gotOID, wantType)
	case user.Type == "user":
		// pgaadauth_create_principal resolves the UPN itself, so there is no
		// declared object ID to compare against.
		return fmt.Errorf("role %q already exists on the server, bound to the Microsoft Entra user with object ID %s; "+
			"the provider cannot verify that this is the user the UPN names now. "+
			"If it is, adopt the role with terraform import; otherwise drop it", user.Name, gotOID)
	case !strings.EqualFold(gotOID, user.ObjectID):
		return fmt.Errorf("role %q already exists on the server, bound to Microsoft Entra object ID %s, not %s: drop or rename it", user.Name, gotOID, user.ObjectID)
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// checkPgaadauthExtension verifies that Microsoft Entra authentication is
// enabled on this Azure PostgreSQL Flexible Server. It does so by checking
// whether pgaadauth_create_principal exists in pg_proc.
//
// pgaadauth is NOT a user-installable extension — it is a built-in Azure
// capability that becomes available when Entra auth is enabled at the server
// level. It never appears in pg_extension and cannot be installed via
// CREATE EXTENSION. The raw failure when it is absent is SQLSTATE 42883
// ("function does not exist"), which looks like a provider bug rather than a
// setup problem — hence this targeted pre-flight check.
//
// To enable Entra auth on the server:
//
//	Azure Portal → PostgreSQL Flexible Server → Authentication
//	→ Authentication method: "PostgreSQL and Microsoft Entra authentication"
//	→ Set a Microsoft Entra admin → Save
func checkPgaadauthExtension(ctx context.Context, sysPool pgxConn) error {
	var count int
	err := sysPool.QueryRow(ctx,
		"SELECT COUNT(*) FROM pg_proc WHERE proname = 'pgaadauth_create_principal'",
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("checking for pgaadauth_create_principal: %w", err)
	}
	if count == 0 {
		// Multi-line user-facing diagnostic; staticcheck's ST1005 (lowercase
		// first letter, no trailing punctuation) does not fit a help text whose
		// first word is the proper noun "Microsoft".
		return errors.New( //nolint:staticcheck
			"Microsoft Entra authentication is not enabled on this Azure PostgreSQL Flexible Server\n\n" +
				"Enable it in the Azure Portal:\n" +
				"  1. Go to your PostgreSQL Flexible Server → Authentication\n" +
				"  2. Set Authentication method to \"PostgreSQL and Microsoft Entra authentication\"\n" +
				"  3. Set a Microsoft Entra admin\n" +
				"  4. Save\n\n" +
				"Once enabled, pgaadauth_create_principal becomes available automatically " +
				"in all databases — no CREATE EXTENSION step is required",
		)
	}
	return nil
}

// readUserInto queries pg_roles for user.Name and populates PrincipalID and
// DefaultSchema. Returns pgx.ErrNoRows if the role does not exist.
//
// DefaultLanguage is not populated — PostgreSQL has no equivalent concept;
// the resource layer always writes "" to state.
//
// DefaultSchema is the role's search_path setting ("" when it has none), read
// from rolconfig, where ALTER ROLE ... SET stores it as `search_path=<value>`.
func readUserInto(ctx context.Context, pool pgxConn, user *database.User) error {
	var searchPath string
	if err := pool.QueryRow(ctx,
		"SELECT oid::bigint, COALESCE((SELECT substr(c, 13) FROM unnest(rolconfig) AS c WHERE c LIKE 'search_path=%'), '') FROM pg_roles WHERE rolname = $1",
		user.Name,
	).Scan(&user.PrincipalID, &searchPath); err != nil {
		return err
	}
	user.DefaultSchema = schemaFromSearchPath(searchPath)
	return nil
}

// singleSchema matches a search_path value holding exactly one schema as
// PostgreSQL stores it: bare, or "..."-quoted with "" escaping a quote. RE2's
// \s is the same set PostgreSQL treats as whitespace there.
var singleSchema = regexp.MustCompile(`^\s*(?:"((?:[^"]|"")+)"|([^\s,"]+))\s*$`)

// schemaFromSearchPath returns the schema in a single-schema search_path
// value. Any other value (several schemas, set outside Terraform) is returned
// as stored, so it shows as drift.
func schemaFromSearchPath(s string) string {
	m := singleSchema.FindStringSubmatch(s)
	switch {
	case m == nil:
		return s
	case m[1] != "":
		return strings.ReplaceAll(m[1], `""`, `"`)
	default:
		return m[2]
	}
}
