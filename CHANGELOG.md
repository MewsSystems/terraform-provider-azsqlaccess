# Changelog

## [0.2.7](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.6...v0.2.7) (2026-12-03)


### Bug Fixes

* **postgres:** treat a missing database as a removed user or role member (CLOUD-3772) ([#48](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/48)) ([caa71ae](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/caa71ae78a00387586cb255a4436d9ca847859a5))


### Documentation

* acceptance tests run on same-repository pull requests ([#45](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/45)) ([2cca717](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/2cca71721ab08977481a5b8ef14c414f96d65f22))

## [0.2.6](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.5...v0.2.6) (2026-11-24)


### Bug Fixes

* **postgres:** read default_schema back from the role's search_path ([#43](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/43)) ([d072a60](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/d072a60c89f2cdc657e6d1f21220e2d46ecb03e1))

## [0.2.5](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.4...v0.2.5) (2026-11-24)


### Bug Fixes

* **deps:** bump golang.org/x/net, x/crypto and grpc for govulncheck ([#40](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/40)) ([77903a1](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/77903a1a1b7f418aa779e4e6fbec96a46d2bf2c0))

## [0.2.4](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.3...v0.2.4) (2026-11-24)


### Bug Fixes

* retry user creation while Entra replicates the principal ([#37](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/37)) ([bb5efe0](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/bb5efe091d19ba746f096d59d3cea2ce68340cdb))

## [0.2.3](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.2...v0.2.3) (2026-08-31)


### Bug Fixes

* add plan pre-filght checks ([#24](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/24)) ([41d1a53](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/41d1a539b97e323fbf3b11aacacbce9c5a414b23))

## [0.2.2](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.1...v0.2.2) (2026-08-21)


### Bug Fixes

* **deps:** bump google.golang.org/grpc to v1.82.1 (GO-2026-6061) ([#20](https://github.com/MewsSystems/terraform-provider-azsqlaccess/issues/20)) ([6edf258](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/6edf2586f1a8906f2649cf64b51dc0830e8ac824))

## [0.2.1](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.2.0...v0.2.1) (2026-08-21)


### Bug Fixes

* **postgres:** bound connection pool size and idle lifetime ([0eb6d01](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/0eb6d01bae568551f187f4c31eb6562f62e549c0))

## [0.2.0](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.1.1...v0.2.0) (2026-08-21)


### Features

* **postgres:** adding login username to postgres engine ([d8b4761](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/d8b4761a6d391d32f0fa24b14b62c0e22bd5c1b3))
* **postgres:** adding login username to postgres engine ([d8b4761](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/d8b4761a6d391d32f0fa24b14b62c0e22bd5c1b3))
* **postgres:** adding login username to postgres engine ([daf95f4](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/daf95f4ac0f41b7a10182eaaba71a4c6babaf8ae))

## [0.1.1](https://github.com/MewsSystems/terraform-provider-azsqlaccess/compare/v0.1.0...v0.1.1) (2026-08-01)


### Bug Fixes

* **user:** accept a computed object_id for group and service_principal ([71c0182](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/71c01826098c730718cf526d7e86434ace40c47a))
* **user:** treat unknown object_id as deferred, not absent, for group/service_principal ([e6c0b9c](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/e6c0b9cf26b93208c2abac9a2d87e7747e4ea910))

## 0.1.0 (2026-07-01)


### Features

* initial public release ([c57c909](https://github.com/MewsSystems/terraform-provider-azsqlaccess/commit/c57c909ddebe2c38ccca8fa84b3d145f6af960f4))

## 0.1.0 (Unreleased)

FEATURES:
