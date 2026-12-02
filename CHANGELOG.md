# Changelog

## 1.10.1 (2026-12-02)

### Notes

* The provider is unchanged from 1.10.0. This release is the first one built, signed and published by the new release pipeline. The GitHub repository now only carries the docs and release assets the Terraform Registry reads.

## [1.10.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.9.0...v1.10.0) (2026-12-02)

### Features

* Manage a folder's permissions in the Entra ID plugin's authorization matrix, which Jenkins checks when the controller's authorization is the Entra ID matrix, with `type = "azure_ad"` on the `jenkins_folder` `security` block. An omitted `type` keeps writing the Matrix Authorization Strategy property. The provider reads and changes the Entra ID matrix only while a block selects `azure_ad`, so folders whose Entra ID permissions are kept in Jenkins plan no change, and the first plan that adopts an existing matrix warns and lists the entries it would remove. ([#23](https://github.com/pubg/terraform-provider-jenkins/pull/23))
* Manage the usage guides the `jenkins-mcp` plugin serves to MCP clients with `jenkins_mcp_guide`. A guide named like a bundled one overrides it, and destroying the resource restores the bundled guide. ([#23](https://github.com/pubg/terraform-provider-jenkins/pull/23))

## [1.9.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.8.1...v1.9.0) (2026-11-28)

### Features

* Manage the GitHub Enterprise Server API endpoint and the access strategies of a GitHub App credential with `api_uri`, `repository_access_strategy`, `owner`, `repositories` and `default_permissions_strategy` on `jenkins_credential_github_app`. The defaults are what the GitHub Branch Source plugin stores for a credential that sets none of them, so existing credentials plan no change. ([#20](https://github.com/pubg/terraform-provider-jenkins/pull/20))
* Manage the GitLab Branch Source plugin's personal and group access token credentials with `jenkins_credential_gitlab_access_token`. ([#20](https://github.com/pubg/terraform-provider-jenkins/pull/20))

### Bug Fixes

* Keep a credential's stored secret when an update does not change it, such as a description change or a secret in `ignore_changes`. Before, Jenkins stored an empty GitHub App private key, secret text, password, AWS secret key, Azure client secret or Vault AppRole secret ID, and dropped an SSH key's passphrase. ([#20](https://github.com/pubg/terraform-provider-jenkins/pull/20), [#21](https://github.com/pubg/terraform-provider-jenkins/pull/21))
* Describe the GitHub App private key as PKCS#8, the format the plugin requires, with the `openssl` conversion from the PKCS#1 key GitHub issues. ([#20](https://github.com/pubg/terraform-provider-jenkins/pull/20))

## [1.8.1](https://github.com/pubg/terraform-provider-jenkins/compare/v1.8.0...v1.8.1) (2026-11-28)

### Notes

* The provider is unchanged from 1.8.0. This release is the first one published by pushing a version tag, following HashiCorp's provider scaffolding, instead of through a release-please Release PR ([#18](https://github.com/pubg/terraform-provider-jenkins/pull/18)).

## [1.8.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.7.0...v1.8.0) (2026-11-25)

### Features

* Manage how long an idle agent Pod is kept and which builds may use it with `idle_minutes` and `node_usage_mode` on `jenkins_kubernetes_pod_template`. Both default to what the Kubernetes plugin stores when they are unset, so existing Pod Templates plan no change. ([#16](https://github.com/pubg/terraform-provider-jenkins/pull/16))

## [1.7.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.6.1...v1.7.0) (2026-11-25)

### Features

* Manage folder-level Pipeline libraries with `pipeline_libraries` on `jenkins_folder`. Each library is retrieved from a Git repository. Omit the attribute to leave the folder's libraries unmanaged, or set it to an empty list to remove them. ([#14](https://github.com/pubg/terraform-provider-jenkins/pull/14))

## [1.6.1](https://github.com/pubg/terraform-provider-jenkins/compare/v1.6.0...v1.6.1) (2026-11-25)

### Bug Fixes

* Import an existing `jenkins_credential_oidc_id_token` without replacing it, so Jenkins keeps its signing key. Descriptions outside ISO-8859-1, such as Korean, are now read back correctly. ([#12](https://github.com/pubg/terraform-provider-jenkins/pull/12))

## [1.6.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.5.1...v1.6.0) (2026-11-25)

### Features

* Manage OpenID Connect id token credentials with `jenkins_credential_oidc_id_token`. Jenkins generates and keeps the signing key, and `effective_issuer` reports the issuer the tokens carry. ([#10](https://github.com/pubg/terraform-provider-jenkins/pull/10))

## [1.5.1](https://github.com/pubg/terraform-provider-jenkins/compare/v1.5.0...v1.5.1) (2026-11-19)

### Bug Fixes

* Preserve Secret File contents when updating only credential metadata. Changes to the configured file or its write-only version still replace the file. ([#8](https://github.com/pubg/terraform-provider-jenkins/pull/8))

## [1.5.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.4.0...v1.5.0) (2026-11-19)

### Features

* Configure shared environment variables, the agent container, annotations, and volumes with `jenkins_kubernetes_pod_template`. ([#6](https://github.com/pubg/terraform-provider-jenkins/pull/6))

### Bug Fixes

* Serialize Cloud and Pod Template writes from the same provider client to avoid concurrent updates to the Jenkins Cloud list. ([#6](https://github.com/pubg/terraform-provider-jenkins/pull/6))

## [1.4.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.3.0...v1.4.0) (2026-11-18)

### Features

* Manage Kubernetes Clouds and Pod Templates directly through Jenkins. Manage each Folder's permitted Clouds with `jenkins_folder.permitted_kubernetes_clouds`. ([#4](https://github.com/pubg/terraform-provider-jenkins/pull/4))

### Bug Fixes

* Update Go and HTTP dependencies to resolve security scan findings. ([#4](https://github.com/pubg/terraform-provider-jenkins/pull/4))

## [1.3.0](https://github.com/pubg/terraform-provider-jenkins/compare/v1.2.8...v1.3.0) (2026-10-02)


### Features

* **config-file:** manage global and folder-scoped config files ([38348aa](https://github.com/pubg/terraform-provider-jenkins/commit/38348aa0c78df409e29030034aa8b56f431ac4d3))
* **config-file:** support folder-scoped managed files ([8e6520d](https://github.com/pubg/terraform-provider-jenkins/commit/8e6520d2f93cc35f99bdde204b597b76011c04fa))
* init ([dccb629](https://github.com/pubg/terraform-provider-jenkins/commit/dccb62961a49b8d7b1107b6d3bbbba3187dff35c))
* prepare pubg Jenkins provider releases ([0bace36](https://github.com/pubg/terraform-provider-jenkins/commit/0bace36fddc99c4e44b91bf94295c506e4577c8a))
* prepare pubg Jenkins provider releases ([5708c04](https://github.com/pubg/terraform-provider-jenkins/commit/5708c04fa08f518afb46ac36b8868fabfd77093d))

## [1.2.8](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.7...v1.2.8) (2026-09-17)


### Bug Fixes

* **folder:** reject a second security block at plan time ([#219](https://github.com/namecheap/terraform-provider-jenkins/issues/219)) ([71009e8](https://github.com/namecheap/terraform-provider-jenkins/commit/71009e807bd3931f1a75e08bc774395e242d8f25))
* **folder:** report the server's security block on refresh ([#220](https://github.com/namecheap/terraform-provider-jenkins/issues/220)) ([e8498f0](https://github.com/namecheap/terraform-provider-jenkins/commit/e8498f076fbb21f5d1f876bebc5b287f3886158c))
* let a Jenkins 404 reach the caller as a status, not a decode error ([#228](https://github.com/namecheap/terraform-provider-jenkins/issues/228)) ([a7484ff](https://github.com/namecheap/terraform-provider-jenkins/commit/a7484ffa3bceec54cb3eea6ae00770c95727504c))

## [1.2.7](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.6...v1.2.7) (2026-09-09)


### Bug Fixes

* **deps:** bump google.golang.org/grpc from 1.83.1 to 1.83.2 ([#216](https://github.com/namecheap/terraform-provider-jenkins/issues/216)) ([dc81e78](https://github.com/namecheap/terraform-provider-jenkins/commit/dc81e78e541374091439d5929119dd38e303ec38))

## [1.2.6](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.5...v1.2.6) (2026-08-25)


### Bug Fixes

* bump Go to 1.26.6 to pick up stdlib security fixes flagged by govulncheck ([#208](https://github.com/namecheap/terraform-provider-jenkins/issues/208)) ([c9d8f75](https://github.com/namecheap/terraform-provider-jenkins/commit/c9d8f75e7083becbe001f3893eaa19bf423c4c92))
* **deps:** update transitive Go dependencies to latest versions ([#209](https://github.com/namecheap/terraform-provider-jenkins/issues/209)) ([f4221d3](https://github.com/namecheap/terraform-provider-jenkins/commit/f4221d366ed5c8f0f020362683a5cdca0333ad36))

## [1.2.5](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.4...v1.2.5) (2026-08-08)


### Bug Fixes

* **deps:** bump github.com/go-git/go-git/v5 from 5.19.1 to 5.19.2 ([#203](https://github.com/namecheap/terraform-provider-jenkins/issues/203)) ([41cac77](https://github.com/namecheap/terraform-provider-jenkins/commit/41cac772710724c0308ffb01466138c27a74a689))
* **deps:** bump github.com/hashicorp/terraform-plugin-log from 0.10.0 to 0.11.0 in the gomod group ([#202](https://github.com/namecheap/terraform-provider-jenkins/issues/202)) ([491c0fd](https://github.com/namecheap/terraform-provider-jenkins/commit/491c0fdc41fddff75ec20ec908b5b2dfa2d76954))

## [1.2.4](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.3...v1.2.4) (2026-08-05)


### Bug Fixes

* **folder:** normalize nil permissions slice to empty Set ([#192](https://github.com/namecheap/terraform-provider-jenkins/issues/192)) ([50a4ae5](https://github.com/namecheap/terraform-provider-jenkins/commit/50a4ae5d484ac546b202f0a45582858cc516fef9))

## [1.2.3](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.2...v1.2.3) (2026-08-04)


### Bug Fixes

* **folder:** preserve empty-permissions security block on read ([#190](https://github.com/namecheap/terraform-provider-jenkins/issues/190)) ([8757b5d](https://github.com/namecheap/terraform-provider-jenkins/commit/8757b5d2d5e637deab86ec8183fcbdfe61849096))

## [1.2.2](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.1...v1.2.2) (2026-08-04)


### Bug Fixes

* **folder:** use a Set for security.permissions to avoid apply-time consistency errors ([#188](https://github.com/namecheap/terraform-provider-jenkins/issues/188)) ([bf64936](https://github.com/namecheap/terraform-provider-jenkins/commit/bf649365a75873c628bbd7b6824b2707fc9e2dec))


### Notes

* **folder:** `security.permissions` changed from a list to a set in this release. Configuration and existing state are unaffected, but expressions that index into the attribute (`...permissions[0]`) and policy checks keyed on the `security.0.permissions.0` flatmap path stop working. See the [Upgrading to v1.2.2](https://registry.terraform.io/providers/namecheap/jenkins/latest/docs/guides/upgrading-to-1.2.2) guide. This note was added retroactively ([#196](https://github.com/namecheap/terraform-provider-jenkins/issues/196)); a schema type change warrants a `!`/`BREAKING CHANGE:` footer so the release automation cuts a minor rather than a patch.

## [1.2.1](https://github.com/namecheap/terraform-provider-jenkins/compare/v1.2.0...v1.2.1) (2026-07-27)


### Bug Fixes

* **deps:** update dependencies to latest patch versions ([#183](https://github.com/namecheap/terraform-provider-jenkins/issues/183)) ([d4213f3](https://github.com/namecheap/terraform-provider-jenkins/commit/d4213f306df770ea4dcfc81ff8086420a6c98be3))
