# Changelog

## [1.0.0](https://github.com/SchulteDev/Sse-BelMngr-Hermine/compare/v0.1.3...v1.0.0) (2026-12-29)


### ⚠ BREAKING CHANGES

* **cli:** --log-level no longer accepts trace, warning, fatal or panic; use debug, warn or error. An invalid level fails the run instead of falling back to info.
* **cli:** --config/-c is no longer supported; set options as environment variables or in a .env file.

### Features

* **belegmanager:** detect re-imported files by SHA-256 content hash ([b854f0e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/b854f0ed71cf6e470da93f07258064e564a08d7a))
* **cli:** accept only slog's log levels ([0ab4d4f](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/0ab4d4fc73a8ddeba9f6348fedd61226a2deaf61))
* **cli:** add --version flag ([e21df2a](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e21df2a2c8c8adac5f4088765636f14752d35c00))
* **cli:** exit with code 2 when documents failed to import ([8f828cf](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8f828cf5f75e7e94737306376a98f6b5828db0eb))
* **cli:** import .jpeg files with the default glob ([632c43d](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/632c43d8519ccac90fd83174ae11f87272f15044))
* **cli:** keep all database backups by default ([9507a66](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/9507a66c7201ef528b3f93b70d047c1f9d7f9248))
* **cli:** remove viper and the --config file option ([06521e0](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/06521e03614467feb0b46180fac4aaafca82de70))
* **import:** skip unchanged already-imported files before analysis ([131ce31](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/131ce313006de94f6036078252af41912561c8e4))


### Bug Fixes

* **belegmanager:** create copies with mode 0600 instead of the source's ([43f724f](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/43f724f67b3d2cb678a9a625255b1bef89b4dbb0))
* **belegmanager:** escape the database path in the SQLite URI ([7ae5e49](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/7ae5e49ea2a7ce0d116a800d7249a769c14321d7))
* **belegmanager:** number copies whose name is taken within the same second ([a214110](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/a214110aed7b8557710b7907353c26fd5d938352))
* **belegmanager:** remove the copy when closing the source fails ([c6bd0d9](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/c6bd0d96781402f20c5f5abb965a07aec72fe60a))
* **belegmanager:** treat a link to a missing Beleg as no Beleg ([1b2c087](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1b2c087cd6fd13ddc77af4fdf7f37e46ebb05eda))
* **cli:** build the XDG documents-dir parser and its test only on non-Windows ([144bf8d](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/144bf8d40c399cfff863638aae4d782f4fe84a79))
* **cli:** ignore CONFIG env var for --config; let Renovate update Go tools ([462abf5](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/462abf5e59fa6148d78e70c234c9bd6478d51534))
* **cli:** import only files, not directories matching the glob ([207e950](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/207e950e7b9067f3d2a5acf5949361507833f662))
* **cli:** reject a --di-endpoint that is not an http(s) URL ([e5781e6](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e5781e6131b5543e880bd1bca14f4656dbd43deb))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.1 ([#100](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/100)) ([43742aa](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/43742aa02ca441381bfd9e16c52e087d4dbeb61e))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.2 ([#101](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/101)) ([e7a08f5](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e7a08f5770bbf58a2e78830d460dd426d73aae45))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.3 ([#105](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/105)) ([c26c659](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/c26c6599211a2d496cf9794ee9860c3161794cad))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.4 ([#108](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/108)) ([436b44a](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/436b44a6a106cd2ae26e5538d9a6a2d2e73074bd))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.7 ([#113](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/113)) ([ff62d79](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/ff62d7966a278445ee715fb5ab0975344c0adc66))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.9 ([#138](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/138)) ([63e5905](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/63e5905568c288ec7e72b2f8f187f73bc6f54d37))
* **deps:** update module github.com/sirupsen/logrus to v1.10.0 ([#89](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/89)) ([6296a73](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/6296a7394744ebc1371a6cc355062c38789d0cbd))
* **deps:** update module github.com/sirupsen/logrus to v1.10.1 ([#92](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/92)) ([1c049ba](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1c049bad8b053cd5bad5c3f0029e1369621029fc))
* **deps:** update module github.com/sirupsen/logrus to v1.10.2 ([#96](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/96)) ([0842e6e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/0842e6e68a70eea4d99ba4862579da989927fe62))
* **deps:** update module github.com/spf13/pflag to v1.1.0 ([#110](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/110)) ([500e244](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/500e24401696b0d49b7fca476b4abb7b161fed95))
* **deps:** update module github.com/stretchr/testify to v1.12.0 ([#91](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/91)) ([74497fb](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/74497fb2737a299fba8886cf46e92269158fe91a))
* **deps:** update module github.com/stretchr/testify to v1.12.1 ([#93](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/93)) ([04c4bf1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/04c4bf1c0fa29bf064cdaa197ebf640b2bdc5451))
* **deps:** update module golang.org/x/sys to v0.50.0 ([#116](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/116)) ([5eb9da3](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/5eb9da37042d537ed76ab52adca4e339377dab83))
* **deps:** update module golang.org/x/sys to v0.51.0 ([#126](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/126)) ([4232e74](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/4232e74386446e33c3aad8110c0e53e66af68b75))
* **deps:** update module modernc.org/sqlite to v1.48.0 ([#67](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/67)) ([7ee8b6f](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/7ee8b6f985f45cfa77b1dbc4ab41ab5e3a8f0a6c))
* **deps:** update module modernc.org/sqlite to v1.48.1 ([#69](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/69)) ([3637106](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/36371063309be588c0aa64b9d99e512bc2c02856))
* **deps:** update module modernc.org/sqlite to v1.48.2 ([#71](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/71)) ([1b91e63](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1b91e636e4a40271b0a91cf3ecf00a9f74f65376))
* **deps:** update module modernc.org/sqlite to v1.49.0 ([#72](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/72)) ([4b952ca](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/4b952cad9424aa9c6ec6b29239c73bb55f2929fd))
* **deps:** update module modernc.org/sqlite to v1.49.1 ([#73](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/73)) ([60ad849](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/60ad849b14afbaa28702be16836ad435c6f0aba0))
* **deps:** update module modernc.org/sqlite to v1.50.0 ([#75](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/75)) ([dfe85df](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/dfe85df277e5abd50f35e22c1d457f6c7ea05238))
* **deps:** update module modernc.org/sqlite to v1.50.1 ([#78](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/78)) ([68c7555](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/68c7555acdeca1b98d96a7a9bc062eec72b63379))
* **deps:** update module modernc.org/sqlite to v1.51.0 ([#79](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/79)) ([47fcb23](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/47fcb23dfbb80e0dd37d7b08328f5d17ab56dfcc))
* **deps:** update module modernc.org/sqlite to v1.52.0 ([#81](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/81)) ([2846dc7](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/2846dc71721fc008a7146839a6137de555d28981))
* **deps:** update module modernc.org/sqlite to v1.53.0 ([#83](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/83)) ([4550839](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/4550839cc3d033f853a84920cb8457244b94a19c))
* **deps:** update module modernc.org/sqlite to v1.54.0 ([#87](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/87)) ([9e03773](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/9e0377342c623344dd99fe3a36b8d6f47da3b988))
* **deps:** update module modernc.org/sqlite to v1.55.0 ([#86](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/86)) ([e3afcc0](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e3afcc0dda7ad1c8b577d31446e2e6ccd93eae05))
* **deps:** update module modernc.org/sqlite to v1.56.0 ([#88](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/88)) ([f33fce1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/f33fce1d9dc99c2beef18b7977e0ea4b3bff2b8b))
* **deps:** update module modernc.org/sqlite to v1.57.0 ([#95](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/95)) ([1c45e37](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1c45e3720e73be11152def34dd40d351af6f6c6b))
* **deps:** update module modernc.org/sqlite to v1.58.0 ([#98](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/98)) ([c381edf](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/c381edfd2f41e54adebd0b7411d9f2cceaf7c641))
* **deps:** update module modernc.org/sqlite to v1.59.0 ([#99](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/99)) ([0966c3c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/0966c3cc5604198d0ea6a0c5b2637498e1a49dcf))
* **deps:** update module modernc.org/sqlite to v1.60.0 ([#102](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/102)) ([ea59ab8](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/ea59ab8f2fcbe076727903d68c1d74eb1a07eb47))
* **deps:** update module modernc.org/sqlite to v1.60.1 ([#103](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/103)) ([5129e26](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/5129e2684aecf786ef7f0ccbb5c6b8483c571ac5))
* **deps:** update module modernc.org/sqlite to v1.61.0 ([#107](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/107)) ([e88cf01](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e88cf0133eccfe8d8c94e912189fda335c1d173d))
* **deps:** update module modernc.org/sqlite to v1.61.1 ([#109](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/109)) ([5b82714](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/5b8271478879056dbfd7e72955aa15a6a07ed6fd))
* **deps:** update module modernc.org/sqlite to v1.62.0 ([#111](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/111)) ([0e23276](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/0e23276458fcf2d86adc40b51cd524b843b8ead6))
* **deps:** update module modernc.org/sqlite to v1.63.0 ([#114](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/114)) ([610786f](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/610786f206d469d23388844cd01db13cd4b2021e))
* **deps:** update module modernc.org/sqlite to v1.64.0 ([#115](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/115)) ([bd1223b](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/bd1223b4ef0b0f26cc5e1e191c882a5211e76566))
* **docintel:** clamp Retry-After between the backoff and one minute ([2baaf84](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/2baaf84ae8f22007111e523270004efb8a105eb6))
* **docintel:** do not cut off uploads that take longer than 30 seconds ([fabd236](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/fabd2367663377b52e10745b207f37fcbd2e66c7))
* **docintel:** fail fast on permanent errors and report the last attempt ([24ad7ed](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/24ad7edd37340cc68e88f06ff7160c64d27c17b0))
* **docintel:** report a cancellation after a hung request as such ([728bbd1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/728bbd1b54d61189282e86b73b71f5070d86dcec))
* **importer:** escape spreadsheet formulas in the import log ([65810ec](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/65810ece859258867884b113656552651572c892))
* **importer:** import only the first invoice of a file ([d80c77d](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/d80c77d4fc341432625f556cdb65df5f0cfd377f))
* **import:** never link two Belege to the same unassigned asset ([f0cb724](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/f0cb724f6dd8b6ee21cedea5fc01d2a6a088369a))
* **import:** recognize re-imports by content and never overwrite a Beleg ([960e25a](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/960e25a8dd9889d2815f3a0866c4a5a225fc169c))
* **import:** skip a file if any asset with its content has a Beleg ([083514d](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/083514df0361ce55846022620868d534f32a58f3))
* name backup and import log after one millisecond run timestamp ([0732b47](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/0732b47699993ff653a1fda9428c6818649aead1))
* roll back failed imports, terminate DI polling and harden backups ([7aa4702](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/7aa4702c3b9b70cfd19d8b8d9e61b98f9972792a))

## [0.1.3](https://github.com/SchulteDev/Sse-BelMngr-Hermine/compare/v0.1.2...v0.1.3) (2026-03-17)


### Bug Fixes

* **deps:** update module modernc.org/sqlite to v1.46.2 ([#65](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/65)) ([1b71c9c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1b71c9cde45377b606907824fc2c478e4b591b2e))
* **deps:** update module modernc.org/sqlite to v1.47.0 ([#66](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/66)) ([56361dc](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/56361dcc18dc83ed0b3ab8a9613b282c42a158d8))
* Improve nil pointer handling in CSV log conversion functions ([1dc74d9](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1dc74d9b3b6f48ef61b0c51d8aadd8d5658265a6))
* Update VAT parsing logic to handle additional formats and edge cases ([8c7b58e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8c7b58e51a527cf2d84c87632c8b5df1db0a8c09))

## [0.1.2](https://github.com/SchulteDev/Sse-BelMngr-Hermine/compare/v0.1.1...v0.1.2) (2026-03-09)


### Bug Fixes

* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.10.0 ([#57](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/57)) ([23928b7](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/23928b7f982dfdb39029562eb2b2a3ed87c1fa0f))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.9.0 ([#22](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/22)) ([2e8bc7a](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/2e8bc7a84c98dd681969052f817ec330c10324b7))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.9.1 ([#26](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/26)) ([8d9173e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8d9173e67bdea344c47a7f2231066884f88e729a))
* **deps:** update module github.com/bmatcuk/doublestar/v4 to v4.9.2 ([#48](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/48)) ([6b9614b](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/6b9614ba963cfc20387f42f4535e46244d56511f))
* **deps:** update module github.com/sirupsen/logrus to v1.9.4 ([#50](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/50)) ([54d1753](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/54d1753e2c630840adc631552b137f7987962174))
* **deps:** update module github.com/spf13/cobra to v1.10.0 ([#32](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/32)) ([b8912c1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/b8912c16f878f0f4be0391bcf07256dfdb766959))
* **deps:** update module github.com/spf13/cobra to v1.10.1 ([#33](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/33)) ([1a99830](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/1a9983043baf1f31b8b9e1b139f29e8a8eeb94eb))
* **deps:** update module github.com/spf13/cobra to v1.10.2 ([#43](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/43)) ([817dbb8](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/817dbb80bb5a23aca9fd5a6d081fb7a017fc5957))
* **deps:** update module github.com/spf13/pflag to v1.0.10 ([#34](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/34)) ([e2ab554](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e2ab55485c7d6bc1aafe3cc2a0ec176749f2b0a2))
* **deps:** update module github.com/spf13/pflag to v1.0.7 ([#24](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/24)) ([31843bc](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/31843bc04919ab3d545a46d39d1d8577b944ba0f))
* **deps:** update module github.com/spf13/pflag to v1.0.9 ([82bb27b](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/82bb27bf7c5197080cf750efe2ea0e53cc7c89a9))
* **deps:** update module github.com/spf13/viper to v1.21.0 ([#36](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/36)) ([cce3a94](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/cce3a94958e410de9fa2ec594277eb14028c4d2a))
* **deps:** update module github.com/stretchr/testify to v1.11.0 ([#29](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/29)) ([03c7495](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/03c7495d2f78a7f29f0b540cd7c7147a74b2e6eb))
* **deps:** update module github.com/stretchr/testify to v1.11.1 ([#30](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/30)) ([40f9dfc](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/40f9dfce1d9f7d066205955622c6928a25e3ac62))
* **deps:** update module modernc.org/sqlite to v1.38.1 ([#25](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/25)) ([abb9726](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/abb97268b8eb574ce9324c09d8511662a4ff2e67))
* **deps:** update module modernc.org/sqlite to v1.38.2 ([#27](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/27)) ([d3fb422](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/d3fb42265928b652ade21e9050bcd3a41aee5c9a))
* **deps:** update module modernc.org/sqlite to v1.39.0 ([#37](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/37)) ([b3aae41](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/b3aae41b28d79e1f618b3f46d618b678305d0f5d))
* **deps:** update module modernc.org/sqlite to v1.39.1 ([#38](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/38)) ([b3162fd](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/b3162fd0b8e7513f992809d8ef8833a3882e5c36))
* **deps:** update module modernc.org/sqlite to v1.40.0 ([#39](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/39)) ([e8ef226](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e8ef22658ad370120c46a8368bf7caf1cedf595c))
* **deps:** update module modernc.org/sqlite to v1.40.1 ([#41](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/41)) ([d0c0bf8](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/d0c0bf8331b4deb183a955040e4cc52a20ec98b9))
* **deps:** update module modernc.org/sqlite to v1.41.0 ([#44](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/44)) ([7cac22e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/7cac22ea796fa42a6b78c33d063949f1db5e29f4))
* **deps:** update module modernc.org/sqlite to v1.42.1 ([#45](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/45)) ([0520625](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/05206253b4439575d8c44a8712c3f500a28ec6fc))
* **deps:** update module modernc.org/sqlite to v1.42.2 ([#46](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/46)) ([620863c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/620863caef443b6c00ff11d2a05c05188788c2b4))
* **deps:** update module modernc.org/sqlite to v1.43.0 ([#47](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/47)) ([79c6218](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/79c6218a4a849363875f534482d720813223cfb4))
* **deps:** update module modernc.org/sqlite to v1.44.0 ([#49](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/49)) ([76a9f1c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/76a9f1c7766d8891cc1745bf88a6ce0a53b4a9d3))
* **deps:** update module modernc.org/sqlite to v1.44.1 ([#51](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/51)) ([edcc828](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/edcc82843cfcef8c2916723ef49bdfd8bf6ac7e4))
* **deps:** update module modernc.org/sqlite to v1.44.2 ([#52](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/52)) ([3e34c1c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/3e34c1ca412ac6a18ce4b784cebd06622e0c9705))
* **deps:** update module modernc.org/sqlite to v1.44.3 ([#56](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/56)) ([5d01070](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/5d010700979b0b5c8f00ae5544b60f9aab860c7a))
* **deps:** update module modernc.org/sqlite to v1.45.0 ([#59](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/59)) ([531bd0e](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/531bd0e228469a0fc0a46d5238cc4d213bbb8b8c))
* **deps:** update module modernc.org/sqlite to v1.46.0 ([#61](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/61)) ([36ad9c2](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/36ad9c27534b72f6a686e4954441529f3f93956b))
* **deps:** update module modernc.org/sqlite to v1.46.1 ([#62](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/62)) ([8e28118](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8e28118876c28d94042aa6617ad5f7f5713805ce))
* Handle whitespace in VAT percentage parsing ([73ed6bf](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/73ed6bfe68603d5230c4dcc969fbf18c3a80998b))

## [0.1.1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/compare/v0.1.0...v0.1.1) (2025-07-03)


### Bug Fixes

* Add DB semaphore and file cleanup on asset creation failure ([af71512](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/af715124ce293a425ea7c068324333d0763d2ea9))
* **deps:** update module github.com/spf13/cobra to v1.9.0 ([#13](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/13)) ([6032bae](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/6032bae745ec94103035573d50aa5962673ed30f))
* **deps:** update module github.com/spf13/cobra to v1.9.1 ([#14](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/14)) ([d7d4b17](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/d7d4b17fc0df5a593f37dad4add2f7192df6bce4))
* **deps:** update module github.com/spf13/pflag to v1.0.6 ([#11](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/11)) ([2d6fa79](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/2d6fa799320faeb871c8eae52eed1586c8047470))
* **deps:** update module github.com/spf13/viper to v1.20.1 ([#16](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/16)) ([f95bb70](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/f95bb70608ba0d2e80ae3dd635f213be2a1879a4))
* **deps:** update module modernc.org/sqlite to v1.35.0 ([#12](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/12)) ([27184af](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/27184afd8a2370044c2c37a00a46231d9d32c2b9))
* **deps:** update module modernc.org/sqlite to v1.36.0 ([#15](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/15)) ([b33d9a2](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/b33d9a23fe9a6b3941b4c85f8b7ddbfdd5679f02))
* **deps:** update module modernc.org/sqlite to v1.37.0 ([#17](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/17)) ([276a59a](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/276a59a0f8f6c5b99dc45b017b84f5a407753c14))
* **deps:** update module modernc.org/sqlite to v1.37.1 ([#20](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/20)) ([78f4f8c](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/78f4f8c567e6f78c7e6d070029110ac199e0b0e6))
* **deps:** update module modernc.org/sqlite to v1.38.0 ([#21](https://github.com/SchulteDev/Sse-BelMngr-Hermine/issues/21)) ([315f4c1](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/315f4c1ea425f052d9af09f0e2f97356d8508586))
* Expand supported file types to include case variations ([c75afeb](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/c75afebad663bf91de0aaf40f2d0454faaf8a3b1))
* Update Go dependencies to their latest versions ([e8d7181](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/e8d7181e59f3a37ac18564412aad257fee412b75))


### Miscellaneous Chores

* **release:** Release v0.1.1 ([8abe714](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8abe714ba02d17ef0ee7413047b4ebfe33d354a4))
* **release:** Release v0.1.1 ([36f4a4d](https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/36f4a4d1e6126f4865d5a04610ab31ebd9537186))

## [0.1.0](https://github.com/SchulteDev/Sse-BelMngr-Hermine/compare/8da05b86c8ae1d9c56defcc186c2d4139a2e9db3...v0.1.0) (2025-01-27)

- Initial release
- += Initial commit: 
  https://github.com/SchulteDev/Sse-BelMngr-Hermine/commit/8da05b86c8ae1d9c56defcc186c2d4139a2e9db3
