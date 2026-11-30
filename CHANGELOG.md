# Changelog

## [0.6.0](https://github.com/ayeshLK/go-dist/compare/v0.5.0...v0.6.0) (2026-11-30)


### ⚠ BREAKING CHANGES

* go_dist_go is no longer on by default; add go to --enable. Commands, flags, and arguments outside the allowlist are refused.

### Features

* make go_dist_go opt-in and limit it to an allowlist ([38b81b9](https://github.com/ayeshLK/go-dist/commit/38b81b92cd03b78bc0dddead332a74fe11f7e8d2))

## [0.5.0](https://github.com/ayeshLK/go-dist/compare/v0.4.0...v0.5.0) (2026-11-30)


### Features

* add go-dist mcp, an MCP server over stdio ([0e78694](https://github.com/ayeshLK/go-dist/commit/0e786940b513cea7b83bfdd26820bf78981bd504))
* add go-dist mcp, an MCP server over stdio (protocol loop) ([7ffa220](https://github.com/ayeshLK/go-dist/commit/7ffa220a19dbda5da7d64271377b5e72c252182a))
* add the MCP tool go_dist_go ([0f47c60](https://github.com/ayeshLK/go-dist/commit/0f47c6042f2e1b1875b2f8b40e0bbe28743c6e1e))
* add the MCP tool go_dist_install ([c67f8aa](https://github.com/ayeshLK/go-dist/commit/c67f8aa73173b49ec35c093a034aa19fa46a0233))
* add the opt-in MCP tools go_dist_use and go_dist_uninstall ([64ac616](https://github.com/ayeshLK/go-dist/commit/64ac616b4e7eb0ca7f873cac48171135952d50b7))
* add the read-only MCP tools go_dist_status and go_dist_list ([417aacf](https://github.com/ayeshLK/go-dist/commit/417aacfeec14a03659d99a919a0e8fddd6f09ea6))


### Bug Fixes

* state what Pdeathsig really covers and test the go process, not its children ([fd8d396](https://github.com/ayeshLK/go-dist/commit/fd8d396857d2e140b448f091a649bdcd10a1b2ee))

## [0.4.0](https://github.com/ayeshLK/go-dist/compare/v0.3.0...v0.4.0) (2026-11-29)


### Features

* add --json to list and version ([4bbdee1](https://github.com/ayeshLK/go-dist/commit/4bbdee1387b0d2d9dce1fbebf59101ca6404f641))
* add go-dist exec ([9e749b8](https://github.com/ayeshLK/go-dist/commit/9e749b8cdfebc48a86a7723dfe0092d1e96a98eb))
* add go-dist status ([7845572](https://github.com/ayeshLK/go-dist/commit/78455727c311724aa3040ce47a510f62cfcc8546))
* give failures distinct exit statuses ([832795f](https://github.com/ayeshLK/go-dist/commit/832795f80d5ccbb61e1b32a6551f659ceef44f28))
* make go-dist agent-ready (exec, status, --json, exit statuses) ([58eeabd](https://github.com/ayeshLK/go-dist/commit/58eeabd81dfc818eff236b0337f85cbfaf4a3ed5))


### Bug Fixes

* address review of the agent-ready CLI ([9fe36ef](https://github.com/ayeshLK/go-dist/commit/9fe36ef6f734403db84776b4dd83cd4ffb495ba0))
* ignore directories in versions/ that are not named like a Go version ([6479c14](https://github.com/ayeshLK/go-dist/commit/6479c142cc9d401b95958cbacc8f36144de00cc4))
* ignore directories in versions/ that are not named like a Go version ([9a81fed](https://github.com/ayeshLK/go-dist/commit/9a81fed47ae83bdc60439b0dbfe85234a4e5b564))

## [0.3.0](https://github.com/ayeshLK/go-dist/compare/v0.2.0...v0.3.0) (2026-11-29)


### Features

* add per-command help and handle --help before commands run ([56a70b2](https://github.com/ayeshLK/go-dist/commit/56a70b2c855787b0d4850a3fe1f3643f4efe1f53))
* per-command help and a short README ([1452f3b](https://github.com/ayeshLK/go-dist/commit/1452f3b8161bb2fbf7007f6e868a6fd4b8f489d4))


### Bug Fixes

* keep a live command's scratch when its pid cannot be seen ([d1f2304](https://github.com/ayeshLK/go-dist/commit/d1f23040a186739e82802adb558b209b2385822b))
* keep a live command's scratch when its pid cannot be seen ([eecb9ce](https://github.com/ayeshLK/go-dist/commit/eecb9ce43e206342069e9988d75cab39eb813bde))
* validate versions in one place and check arguments before creating state ([53d010c](https://github.com/ayeshLK/go-dist/commit/53d010cf777e6f2958743c1c9a6911423919cdec))
* validate versions in one place and check arguments before creating state ([c9e36bc](https://github.com/ayeshLK/go-dist/commit/c9e36bc15691fc32761b9df4022ece999652464d))

## [0.2.0](https://github.com/ayeshLK/go-dist/compare/v0.1.0...v0.2.0) (2026-11-29)


### Features

* make go-dist use work in the current terminal ([febf144](https://github.com/ayeshLK/go-dist/commit/febf144561c60d6f7640f499b2971e749d3c1020))
* make go-dist use work in the current terminal ([e48a10a](https://github.com/ayeshLK/go-dist/commit/e48a10a8057519c808297bc7ef8b59bad8d832d9))


### Bug Fixes

* address review on shell integration and stabilise fish/zsh tests ([ff3a423](https://github.com/ayeshLK/go-dist/commit/ff3a4234593b1f3228c9dce9b8788f1f699c1cd5))
* run the go-dist executable with `command` in the fish wrapper ([5503893](https://github.com/ayeshLK/go-dist/commit/55038933b285c410befaf420b110efd7b6f8f53b))

## 0.1.0 (2026-11-29)


### Features

* add `go-dist install latest` ([f478ff8](https://github.com/ayeshLK/go-dist/commit/f478ff8d876b9247370c57fae355426ac151a5eb))
* add `go-dist uninstall` ([13a43e2](https://github.com/ayeshLK/go-dist/commit/13a43e25c21a4417b525259d9330772ac14ce97f))
* add go-dist install latest ([3093be9](https://github.com/ayeshLK/go-dist/commit/3093be9e51f5be43af22b2739cd0581bd47a0738))
* add go-dist uninstall ([226816e](https://github.com/ayeshLK/go-dist/commit/226816ea390a7554e0893876c298b6e92f5f90ea))
* add release and distribution process ([7876ce0](https://github.com/ayeshLK/go-dist/commit/7876ce089a95ac69477e20919e428909e782abab))
* add release and distribution process ([f25ffa5](https://github.com/ayeshLK/go-dist/commit/f25ffa59d8f3fe36973008f63a0e7de7315eb3c1))
* install the toolchain a project requires ([234c046](https://github.com/ayeshLK/go-dist/commit/234c046605e67d386d82c036aab610da764ad190))
* install the toolchain a project requires ([7b16fcf](https://github.com/ayeshLK/go-dist/commit/7b16fcfdf38ebe4b9161dabf503248dad49c8db1))
* keep go-dist state in ~/.go-dist ([23a5284](https://github.com/ayeshLK/go-dist/commit/23a5284c11ebf1c54282e50c108e49fc0e098701))
* list installed and available Go versions ([1065346](https://github.com/ayeshLK/go-dist/commit/10653464e39a2f9a79913612934037bd96bc7f33))
* list installed and available Go versions ([16e38b0](https://github.com/ayeshLK/go-dist/commit/16e38b0ee39d2174f4af4da6aac3dfdcac6adba6))
* make a fresh install the machine-wide default ([372c701](https://github.com/ayeshLK/go-dist/commit/372c7015f2bebb045a9e205cfe8361e923a925e0))
* make a fresh install the machine-wide default ([2166328](https://github.com/ayeshLK/go-dist/commit/216632899eed9041777fa45e220f878a6a764244))
* one-line install, update, and uninstall ([db99ab2](https://github.com/ayeshLK/go-dist/commit/db99ab2ddb69bcf3e4a4c75c69c2c95bb1d757fa))


### Bug Fixes

* harden archive extraction ([2e2013e](https://github.com/ayeshLK/go-dist/commit/2e2013ef1827adda4e1a684c9b57cecfe3fb0717))
* keep Release Please on 0.x until a deliberate 1.0 ([5ad690a](https://github.com/ayeshLK/go-dist/commit/5ad690ad5e055c7d043460c1fd45d75cae917fa8))
* keep Release Please on 0.x until a deliberate 1.0 ([686ae42](https://github.com/ayeshLK/go-dist/commit/686ae4263c2f205e5e539f35a87b560ee1657aaf))
* make commands safe to interrupt and to run concurrently ([b0693af](https://github.com/ayeshLK/go-dist/commit/b0693af3f1d07f6131c9a089aedf8326f165d898))
* make release asset test independent of locale ([1190a17](https://github.com/ayeshLK/go-dist/commit/1190a1772e685f175593b63b00573081535a3578))
* make switching the default atomic ([2b8de74](https://github.com/ayeshLK/go-dist/commit/2b8de74e8dcba2cc714c0e72249ef7541b75f0ef))
* make switching the default atomic ([c7fdb2b](https://github.com/ayeshLK/go-dist/commit/c7fdb2bcd19d91da045f2eccd727c29b37e616c5))
* start releases at 0.1.0 ([6f9654b](https://github.com/ayeshLK/go-dist/commit/6f9654b2ba45369e46318a0df3e291c9ec235dfc))
* sweep leftover temp links from a killed switch ([bae0f62](https://github.com/ayeshLK/go-dist/commit/bae0f62f2745bb084fbf27ef82b2d760227ac427))
