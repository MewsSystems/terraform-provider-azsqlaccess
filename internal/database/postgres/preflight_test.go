// Copyright (c) Mews Systems
// SPDX-License-Identifier: MPL-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/mews/terraform-provider-azsqlaccess/internal/database"
	"github.com/pashagolub/pgxmock/v5"
)

func expectProbe(pool pgxmock.PgxPoolIface, pgRoles, pgAuthMembers bool) {
	pool.ExpectQuery(probeCatalogAccessSQL).
		WillReturnRows(
			pgxmock.NewRows([]string{"pg_roles", "pg_auth_members", "current_user"}).
				AddRow(pgRoles, pgAuthMembers, "myapp-identity"),
		)
}

// newUngatedConnector is newMockedConnector without the pre-resolved gate, so
// the probe itself runs.
func newUngatedConnector(t *testing.T) (*Connector, pgxmock.PgxPoolIface) {
	t.Helper()
	c, pool, _ := newMockedConnector(t)
	c.gate = &readAccessGate{}
	return c, pool
}

// The default PostgreSQL grants make this the case everyone actually hits.
func TestCheckReadAccess_DefaultGrants_AllowBothScopes(t *testing.T) {
	c, pool := newUngatedConnector(t)
	expectProbe(pool, true, true)

	if err := c.CheckReadAccess(context.Background(), database.ReadScopeUser); err != nil {
		t.Fatalf("user scope: unexpected error: %v", err)
	}
	// Second call must not re-probe — pgxmock would fail on an unexpected query.
	if err := c.CheckReadAccess(context.Background(), database.ReadScopeRoleMember); err != nil {
		t.Fatalf("role_member scope: unexpected error: %v", err)
	}
}

// pg_auth_members is publicly readable by default, but that default is
// revocable, which is the reason this engine is probed at all rather than
// assumed to be fine.
func TestCheckReadAccess_AuthMembersRevoked_AllowsUsersRefusesRoleMembers(t *testing.T) {
	c, pool := newUngatedConnector(t)
	expectProbe(pool, true, false)

	if err := c.CheckReadAccess(context.Background(), database.ReadScopeUser); err != nil {
		t.Fatalf("user scope: unexpected error: %v", err)
	}

	err := c.CheckReadAccess(context.Background(), database.ReadScopeRoleMember)
	if err == nil {
		t.Fatal("role_member scope: expected an error, got nil")
	}
	for _, want := range []string{"pg_catalog.pg_auth_members", "myapp-identity"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestCheckReadAccess_ProbeFailure_IsNotMemoised(t *testing.T) {
	c, pool := newUngatedConnector(t)

	transportErr := errors.New("connection reset by peer")
	pool.ExpectQuery(probeCatalogAccessSQL).WillReturnError(transportErr)

	if err := c.CheckReadAccess(context.Background(), database.ReadScopeUser); !errors.Is(err, transportErr) {
		t.Fatalf("first call: got %v, want it to wrap %v", err, transportErr)
	}

	expectProbe(pool, true, true)
	if err := c.CheckReadAccess(context.Background(), database.ReadScopeUser); err != nil {
		t.Fatalf("second call: unexpected error: %v", err)
	}
}

func TestGetUser_WithoutVisibility_ErrorsRatherThanReportingAbsent(t *testing.T) {
	c, pool := newUngatedConnector(t)
	expectProbe(pool, false, false)

	user, err := c.GetUser(context.Background(), "juan.perez@milanesa.com")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if user != nil {
		t.Errorf("expected no user alongside the error, got %+v", user)
	}
	if !strings.Contains(err.Error(), "pg_catalog.pg_roles") {
		t.Errorf("error %q does not name the catalog", err)
	}
}

func TestGetRoleMember_WithoutVisibility_ErrorsRatherThanReportingAbsent(t *testing.T) {
	c, pool := newUngatedConnector(t)
	expectProbe(pool, false, false)

	rm, err := c.GetRoleMember(context.Background(), "pg_read_all_data", "juan.perez@milanesa.com")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if rm != nil {
		t.Errorf("expected no membership alongside the error, got %+v", rm)
	}
}

// databaseMissingErr mimics pgx's connect failure when the target database has
// been dropped: the server's FATAL 3D000 nested inside the connect error chain.
func databaseMissingErr() error {
	return fmt.Errorf("failed to connect to `database=mydb`: %w", errors.Join(
		fmt.Errorf("server error: %w", &pgconn.PgError{
			Severity: "FATAL",
			Code:     "3D000",
			Message:  `database "mydb" does not exist`,
		}),
	))
}

func TestGetUser_DatabaseMissing_ReportsAbsent(t *testing.T) {
	c, pool := newUngatedConnector(t)
	pool.ExpectQuery(probeCatalogAccessSQL).WillReturnError(databaseMissingErr())

	user, err := c.GetUser(context.Background(), "juan.perez@milanesa.com")
	if err != nil {
		t.Fatalf("a dropped database must read as absent; got %v", err)
	}
	if user != nil {
		t.Errorf("expected no user, got %+v", user)
	}
}

func TestGetRoleMember_DatabaseMissing_ReportsAbsent(t *testing.T) {
	c, pool := newUngatedConnector(t)
	pool.ExpectQuery(probeCatalogAccessSQL).WillReturnError(databaseMissingErr())

	rm, err := c.GetRoleMember(context.Background(), "pg_read_all_data", "juan.perez@milanesa.com")
	if err != nil {
		t.Fatalf("a dropped database must read as absent; got %v", err)
	}
	if rm != nil {
		t.Errorf("expected no membership, got %+v", rm)
	}
}

func TestDeleteRoleMember_DatabaseMissing_NoOp(t *testing.T) {
	c, pool := newUngatedConnector(t)
	pool.ExpectQuery(probeCatalogAccessSQL).WillReturnError(databaseMissingErr())

	if err := c.DeleteRoleMember(context.Background(), "pg_read_all_data", "juan.perez@milanesa.com"); err != nil {
		t.Fatalf("delete against a dropped database must be a no-op; got %v", err)
	}
}

// Only a missing database means the resource is gone; any other server error on
// connect, such as an authentication failure, must still fail the read.
func TestGetUser_OtherConnectError_Propagates(t *testing.T) {
	c, pool := newUngatedConnector(t)
	pool.ExpectQuery(probeCatalogAccessSQL).WillReturnError(
		&pgconn.PgError{Severity: "FATAL", Code: "28000", Message: "no pg_hba.conf entry"},
	)

	if _, err := c.GetUser(context.Background(), "juan.perez@milanesa.com"); err == nil {
		t.Fatal("expected the connect error to propagate")
	}
}

// The probe is memoised per database, so a database dropped after it resolved
// surfaces on the catalog query itself.
func TestGetUser_DatabaseMissingAfterProbe_ReportsAbsent(t *testing.T) {
	c, pool, _ := newMockedConnector(t)
	pool.ExpectQuery(readUserSQL).WithArgs("juan.perez@milanesa.com").WillReturnError(databaseMissingErr())

	user, err := c.GetUser(context.Background(), "juan.perez@milanesa.com")
	if err != nil {
		t.Fatalf("a dropped database must read as absent; got %v", err)
	}
	if user != nil {
		t.Errorf("expected no user, got %+v", user)
	}
}

func TestGetRoleMember_DatabaseMissingAfterProbe_ReportsAbsent(t *testing.T) {
	c, pool, _ := newMockedConnector(t)
	pool.ExpectQuery(checkMembershipSQL).WithArgs("r", "m").WillReturnError(databaseMissingErr())

	rm, err := c.GetRoleMember(context.Background(), "r", "m")
	if err != nil {
		t.Fatalf("a dropped database must read as absent; got %v", err)
	}
	if rm != nil {
		t.Errorf("expected no membership, got %+v", rm)
	}
}

func TestDeleteRoleMember_DatabaseMissingAfterProbe_NoOp(t *testing.T) {
	c, pool, _ := newMockedConnector(t)
	pool.ExpectQuery(checkMembershipSQL).WithArgs("r", "m").WillReturnError(databaseMissingErr())

	if err := c.DeleteRoleMember(context.Background(), "r", "m"); err != nil {
		t.Fatalf("delete against a dropped database must be a no-op; got %v", err)
	}
}
