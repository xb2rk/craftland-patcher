# Kế hoạch refactor Craftland Patcher

**Trạng thái ngày 15/12/2026.** Thiết kế và kế hoạch triển khai, chưa thay đổi code. Đối chiếu audit `e67df24` với nhánh `rebuild-go-tooling` tại `729a3e2`. Working tree còn các thay đổi ASAR/loader và pin đang thử riêng. Khi triển khai, ghi chính xác revision và tập artifact được chọn làm baseline. Các kết quả replay, đo hiệu năng và smoke từ những đợt trước chỉ xác nhận các bản đã chạy khi đó.

- [Audit toàn codebase và đồ thị phụ thuộc](../history/audits/codebase-audit-2026-12-15.md)
- [Thiết kế compiler theo profile và generation](RC4-GENERIC-COMPILER-DESIGN.md)
- [Lộ trình sau khi tích hợp Phase 3.10](cc12/PRODUCTION-INTEGRATION.md)
- [Nghiệm thu G3/G4 và paired generation](../acceptance/RC4-G3-G4.md)
- [Audit REA app.asar](../history/audits/rea-app-asar-2026-12-15.md) ghi bằng chứng về spec và loader. Bản nháp `APP-ASAR-REFACTOR-PLAN.md` trong working tree còn có các thử nghiệm đổi cơ chế patch. Đợt 3 bên dưới chỉ nhận phần tổ chức lại builder và bộ kiểm tra, với parity byte trên cùng stock.

## 1. Kiến trúc đích và hai hợp đồng dữ liệu

Giữ một Go module, hai entrypoint vận hành `fcwrap` và `crafttool`, cùng `fakefc` cho kiểm thử. Thiết kế xoay quanh ba luồng có quyền ghi khác nhau. Tên package trong bảng sau sơ đồ là cách di chuyển khả thi từ code hiện tại. Điều quyết định ranh giới là dữ liệu bàn giao và bên chịu trách nhiệm ghi kết quả.

### 1.1. Sơ đồ luồng và quyền ghi

```mermaid
flowchart TB
  subgraph Preview["1. Preview compile · fcwrap"]
    PRE["Invocation Preview"] --> ROUTE["Đọc profile và chọn route"]
    ROUTE -->|"HIT, rebind, merge hoặc full có thể lưu"| STAGE["Chuẩn bị cặp compiled và EditorGen"]
    ROUTE -->|"Profile chưa xác nhận"| THROUGH["Compiler thật · passthrough"]
    STAGE --> CHECK["Kiểm provenance, binding và input drift"]
    CHECK -->|"Đạt"| PAIR["VerifiedCompileResult"]
    CHECK -->|"Từ chối"| FALL["Bỏ staging và theo fallback hiện hành"]
    PAIR --> WRITE["Một nơi ghi output Preview và snapshot"]
  end
  subgraph Build["2. Build candidate · crafttool"]
    STOCK["Stock, toolchain, catalog spec và cấu hình build"] --> PLAN["Kế hoạch build duy nhất"]
    PLAN -->|"Dry-run"| REPORT["Kết quả kiểm tra, không ghi candidate"]
    PLAN --> PACK["Dựng wrapper, ASAR và bộ loader"]
    PACK --> CAND["ReleaseCandidateManifest và artifact trong out/"]
    CAND --> VERIFY["Verify chính artifact theo hash"]
  end
  subgraph Install["3. Cài đặt và rollback · crafttool"]
    TARGET["Studio đích và release pin nếu cần"] --> PREFLIGHT["Preflight và kế hoạch cài đặt"]
    PREFLIGHT -->|"Dry-run"| SHOW["In kế hoạch"]
    PREFLIGHT -->|"Execute"| APPLY["Backup, áp thay đổi và xác minh hash"]
    APPLY -->|"Lỗi giữa chừng"| ROLLBACK["Phục hồi các mục đã thay"]
  end
  VERIFY --> PREFLIGHT
  APPLY --> STUDIO["Studio thử nghiệm đã cài candidate"]
  STUDIO -. "Run" .-> PRE
  STUDIO -. "Build để Publish" .-> DIRECT["Release passthrough tới compiler thật"]
  DIRECT --> RELEASE["Studio đóng gói Release"]
  RELEASE --> CLIENT["Kiểm package và chạy trên client"]
```

Preview writer là nơi duy nhất của patcher được công bố output Preview và snapshot. Candidate builder chỉ ghi artifact build local. Installer là nơi duy nhất của patcher thay file bản cài Studio. Publish game do Studio sở hữu. Wrapper đi theo `release-direct` và không dùng candidate hay cache Preview để quyết định output Release. ASAR/runtime đã cài vẫn tham gia hành vi của Studio khi đóng gói, vì vậy cần kiểm gói thật và client.

### 1.2. Hợp đồng 1 — Cặp output compile đã xác thực

`VerifiedCompileResult` là tên đề xuất cho dữ liệu truyền trong tiến trình, chưa phải định dạng file mới. Cần phân biệt kết quả staging chưa xác thực, cặp đã xác thực và trạng thái sau khi ghi. Một kết quả compile có thể phục vụ invocation hiện tại nhưng không đủ điều kiện lưu snapshot. Quyết định lưu do policy hiện hành kiểm riêng.

| Thành phần              | Trường tối thiểu và bất biến                                                                                                                                                                                                           |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Danh tính đầu vào       | Project, mode, input key, toolchain/profile digest và identity của symbol đã ghim. Input key dùng cho lookup, generation ID dùng để chứng minh provenance. Hai lần compile cùng input key vẫn có thể sinh generation khác nhau.        |
| Cặp dữ liệu             | Compiled tree, manifest/dependency và đúng EditorGen dùng để diễn giải các binding của tree đó. Cả hai được tham chiếu qua staging được kiểm soát hoặc snapshot đã xác minh.                                                           |
| Provenance và remap     | Generation kết quả, generation cha nếu merge/reuse, registry digest, UIDSeed thô/hiệu lực, registration trước/sau nếu có rebind, cùng bằng chứng remap theo namespace và owner. Tên hay số PropID riêng lẻ chưa đủ chứng minh binding. |
| Bằng chứng và lifecycle | Kết quả kiểm schema, binding và integrity theo route, stdout/stderr, exit code và nơi chịu trách nhiệm dọn staging. Verdict/log lấy từ kết quả. Các trường trong map log không tham gia quyết định ghi.                                |

**Bên tạo.** HIT đọc lại snapshot kèm chứng cứ, rebind/merge tạo cặp từ snapshot và invocation đã ghim, full dùng output và symbol đã xác nhận của lượt full để quyết định quyền lưu. Profile lạ, Release và fallback tiếp tục dùng đường compiler thật theo policy hiện hành.

**Bên kiểm và ghi.** Một nơi áp gate tương ứng route, kiểm drift sát thời điểm ghi và xác nhận compiled/EditorGen đi cặp. Dùng lock và quy tắc staging/restore của project. Hai cây dữ liệu nằm ở hai đích nên không giả định một lệnh rename làm cả hai đổi nguyên tử. Nếu lỗi giữa các bước, không trả `PASS` hoặc ghi snapshot từ cặp dang dở. Trước fallback, phục hồi hoặc làm sạch trạng thái theo hợp đồng đã kiểm thử. Trạng thái báo editor đã serve thành công và trạng thái đã lưu snapshot phải phân biệt được để giữ hành vi lỗi store hiện tại.

**Tương thích.** Adapter đọc/ghi vẫn dùng Meta v4, layout, checksum và legacy reader hiện có. Chỉ cấp quyền HIT theo các gate tương ứng của snapshot cũ. Không tự điền generation hay proof thiếu để biến một snapshot thành hợp lệ. Giữ phép đối chiếu full và negative controls độc lập với code biến đổi graph.

### 1.3. Hợp đồng 2 — Candidate phát hành tự mô tả

`ReleaseCandidateManifest` là tên đề xuất cho mô hình đọc/ghi candidate dùng chung. Manifest chốt identity và nội dung build. Đường dẫn Studio đích, tình trạng process và backup thuộc kế hoạch cài đặt tạo riêng từ candidate và máy đích.

| Thành phần              | Trường tối thiểu và bất biến                                                                                                                                                                                                                                                                                                 |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Nguồn và biến thể build | Version, production/loader-only/custom, wrapper mode và flags có nghĩa, stock ASAR SHA-256, identity toolchain thực sự dùng, input digest của catalog/bootstrap/module khi có liên quan. Thời gian hoặc đường dẫn tạm phục vụ chẩn đoán đứng ngoài định danh nội dung.                                                       |
| Recipe đã thực thi      | Spec ID theo đúng thứ tự apply và dấu vết nội dung đã chọn. Build report liên kết cùng identity để giữ resolved leaves, số replacement, leaf delta và cổng đã chạy. Dry-run dùng cùng recipe và có report, không tạo manifest giả có artifact sẵn sàng cài.                                                                  |
| Inventory cài đặt       | Artifact key, đường dẫn tương đối trong output được quản lý, SHA-256, kích thước, mode nếu có. Bao phủ wrapper, ASAR và manifest/module thuộc `_patchmods` được quản lý. Loader-only và custom có inventory đúng phạm vi. Các file tùy chọn như WASM profiler phải được xác minh riêng và có chính sách rõ khi tham gia cài. |
| Pin và kết quả kiểm     | Verify đọc artifact đã build và xác nhận đúng hash/recipe. Installer kiểm trước khi ghi và kiểm lại các đích đã áp. Release pin chỉ được sinh từ candidate qua gate. Kết quả replay/Publish và phiếu rollback liên kết bằng identity candidate, giữ riêng khỏi hash nội dung để ghi thêm bằng chứng mà không đổi candidate.  |

**Tương thích.** Đợt 3 tạo mô hình trong builder/verify và vẫn xuất pin theo format đã hỗ trợ. Đợt 4 chuyển consumer cài đặt sang cùng mô hình qua adapter cho JSON cũ. Giữ trường legacy và không sửa pin lịch sử. Nếu một pin cũ thiếu hash module chi tiết, dùng mức chứng cứ và quy trình kiểm hiện có của bản đó. Kiểm đầy đủ inventory khi dùng định dạng candidate mới. Sự khác biệt định dạng on-disk, nếu thật sự cần, đi qua test reader tương thích và một quyết định riêng.

Với bản combined mới, **`app.asar` và `_patchmods` là một bộ phát hành**. Dùng một candidate identity để ghim ASAR và toàn bộ payload loader được quản lý. Runtime `manifest.json` mô tả cách loader nạp module. Release manifest ghim hash của chính file đó cùng các module và helper mà nó cần. Chi tiết tạo và cài bộ artifact nằm ở đợt 3–4.

### 1.4. Ranh giới package để migrate

Audit tại `a277c42` đếm 120 file Go nghiệp vụ và 105 file test Go, trong đó wrapper chiếm 62 file nghiệp vụ và 64 file test. Gộp file có chung trách nhiệm. Các hợp đồng trên phải chạy end-to-end trước khi tách một package lớn chỉ để giảm số file hoặc số dòng mỗi thư mục.

| Ranh giới                                                                          | Sở hữu                                                                                                                                                                                                               | Hướng phụ thuộc đích                                                                                                                                                                                              |
| ---------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `cmd/*`, `internal/cli`                                                            | Entrypoint, cờ, help, exit code, định tuyến lệnh và trình bày kết quả                                                                                                                                                | CLI gọi dịch vụ bên dưới. Build, verify, install và publish dùng API nội bộ trực tiếp khi thuộc cùng tiến trình.                                                                                                  |
| `internal/wrapper`                                                                 | Một invocation compiler từ argv thật. Chọn direct/HIT/merge/full, điều phối worker, xác nhận generation và publish output compile                                                                                    | Wrapper gọi `compwire`, `store`, `scunion`, `runtimecfg` và parser thuần. Giữ graph/merge trong wrapper ở bốn đợt này.                                                                                            |
| `internal/compwire` và parser `.fcc`                                               | Codec, schema và thao tác thuần trên wire message. Lexer/declaration parser thuần tách khỏi renderer của generator                                                                                                   | Fake compiler và wrapper có thể chia sẻ codec. Parser dùng chung nằm ở `internal/fccdecl` nếu thực sự có cả caller runtime lẫn generator, giữ API hẹp. Registry, authorization và quyết định remap thuộc wrapper. |
| `internal/store`, `internal/scunion`                                               | `store` sở hữu layout archive, đọc/ghi/copy/lifecycle trên đĩa. `scunion` sở hữu hợp nhất StringCollection                                                                                                           | Cả hai nhận dữ liệu hoặc chính sách qua đầu vào. Không import wrapper. Policy về eligible generation, proof, fallback và phạm vi prune thuộc wrapper.                                                             |
| `internal/asar`, `internal/specs`, `internal/loader`, `internal/asarbuild` đề xuất | `asar` là codec. `specs` sở hữu format, catalog, active order, resolver và gate patch. `loader` sở hữu bootstrap, hợp đồng `_patchmods` và kiểm tra đặc thù loader. `asarbuild` sở hữu pipeline candidate dùng chung | `asarbuild` gọi `asar` và `specs`. `loader` có thể gọi pipeline để build loader-only. `asarbuild` nhận spec loader đã được tạo, tránh phụ thuộc ngược vào `loader`.                                               |
| `internal/release`, `internal/install`, `internal/publish`                         | `release` sở hữu version, manifest, identity và đường dẫn artifact. `install` điều phối build, so pin và chuẩn bị profile. `publish` lập kế hoạch thay thế và áp lên Studio                                          | `install` gọi pipeline build và `publish`. `publish` gọi `release` và loader sync. Các package chia sẻ dữ liệu release, mỗi lệnh giữ điều kiện vào riêng.                                                         |
| `internal/fixture`, `internal/spawn`, `internal/pathutil`                          | Fixture tạo project sạch, spawn dựng môi trường compile, pathutil giữ primitive I/O và path có hợp đồng dùng chung                                                                                                   | Chia sẻ copy-preserve và cấu hình build sau khi đối chiếu semantics. Staging dự án và live install giữ policy riêng cho symlink, đích ghi và lỗi.                                                                 |
| `internal/accept`, `internal/analyze`, `internal/audit`, `internal/ops`            | Nghiệm thu artefact, phân tích log, audit gói Release và chẩn đoán máy                                                                                                                                               | CLI gọi các package này. Nếu chia sẻ parser log hoặc đường dẫn cache, giữ cụm dữ liệu thuần nhỏ và không kéo chúng vào wrapper.                                                                                   |
| `asar-patches/`, `asar-loader/`, `lab/`, `docs/`, `releases/`                      | Spec và harness, runtime JS và bootstrap, probe Python, tài liệu và release pin                                                                                                                                      | Giữ các hợp đồng phát hành hiện có. Spec có thể đổi vị trí trên đĩa khi lookup theo ID đã chạy xuyên pipeline và harness tương ứng.                                                                               |

### Hợp đồng giữ xuyên bốn đợt

- Giữ argv có nghĩa, exit code, stdout/stderr, verdict, JSON log, quy tắc retry, thứ tự gate, mặc định parallel và precedence của CLI/config/env. Giữ profile không được review ở `profile-passthrough` và Publish ở `release-direct` khi dùng đường entry chính thức.
- Giữ snapshot Meta v4, keyspace, checksum, layout, legacy reader, đường remap registration và phạm vi lock/prune. Toolchain identity, input key và generation là ba giá trị khác nhau. Cache HIT phải lấy đúng cặp compiled/EditorGen của snapshot đã được chấp nhận. Refactor cấu trúc tự nó không cần nâng Meta hay xóa cache của người dùng.
- Giữ active spec order, số replacement của từng neo và output ASAR production trên cùng stock. Giữ deny-list ADR-004, bootstrap fail-safe và `DISABLE`. Giữ `warn-off` ở cả những vị trí có trách nhiệm khác nhau cho đến khi có đo riêng console và FE log. Giữ WarmHeavyUIs tắt và trạng thái profiler hiện hành trong phép so sánh.
- Tách commit di chuyển code, commit đổi hành vi có chủ đích và commit sinh release pin. Mỗi đợt có thể revert về candidate đã đánh dấu trước đợt. Live smoke, cập nhật pin phát hành và deploy là các cổng sau khi có candidate, không nằm trong lượt viết kế hoạch này.

### Bằng chứng dẫn tới các ranh giới

- Publish output compile đang đọc registration remap từ map ghi log, còn validator và store phải đọc lại generation context. Cùng một kết quả nghiệp vụ đang đi qua nhiều kênh. [Merge publish](../../internal/wrapper/merge_publish.go) · [Generation validator](../../internal/wrapper/generation_validate.go) · [Snapshot store](../../internal/wrapper/store.go)
- `compwire` đã đóng được ranh giới codec cho wrapper và fake compiler. Archive layer trong `store` đã tách, còn giao dịch ghi snapshot và eligibility vẫn chung đường gọi ở wrapper. [Codec](../../internal/compwire/wire.go) · [Archive store](../../internal/store/compact.go)
- Production staging vừa đọc `active.json` vừa dựa vào danh sách `buildFeatures` để copy trial. COW verify vẫn tham chiếu tên chunk chứa hash mặc dù spec đã dùng resolver. [Staging](../../internal/cli/build.go) · [ASAR verify](../../internal/cli/verify_asar.go) · [Chunk resolver](../../internal/specs/chunk.go)
- Manifest do CLI ghi và `release` đọc bằng hai mô hình. Luồng apply hiện viết wrapper, ASAR rồi sync module. Một lỗi ở bước cuối có thể đến sau khi các bước trước đã ghi xong. [Build](../../internal/cli/build.go) · [Manifest](../../internal/release/release.go) · [Publish](../../internal/publish/publish.go)

## 2. Baseline và cách ghi bằng chứng

Chụp baseline trước khi làm đợt 1 và giữ bản đối chứng có thể tái tạo. Ghi commit, diff local được chọn, `VERSION`, phiên bản Go/Node/Python, hash compiler thật, profile digest, stock ASAR SHA-256, thứ tự spec, hash candidate và phiên bản của cả hai project. Ghi snapshot layout, build flags, cold/warm, đường chạy thực tế, verdict, số spawn và log. Dùng bản sao ổn định của PVZ và DigAPet khi replay. Giữ EditorGen, source và asset cùng mốc. Tách cache và output của baseline khỏi candidate để cả hai có thể chạy lại. Nếu thay đổi ASAR/loader đang thử được chọn làm baseline, đóng băng đúng tập spec và module đó trước khi so refactor.

Lưu bằng chứng cục bộ theo từng đợt dưới `out/` hoặc thư mục test riêng. Các số liệu cần đối chiếu gồm thời gian EditorGen, compile, assets/atlas, scene, số lần full/fallback và route sau lần sửa. Báo riêng các ca cố tình ép fallback. Đối với so sánh hiệu năng, chạy với cùng cấu hình parallel, focus và trạng thái cache. Lấy nhiều lượt trước/sau cùng workload. Kế hoạch này không đặt mục tiêu tăng tốc khi chưa có số đo.

Migrate từng caller bằng adapter tạm ở biên hiện có. Ở bước đầu, đối chiếu dữ liệu cũ/mới hoặc kế hoạch cũ/mới trong test, rồi chuyển quyền ghi sang đúng một implementation tại một thời điểm. Giữ một lần thực thi compiler thật cho mỗi route cần chạy compiler. Replay đối chứng chạy ngoài invocation người dùng. Dọn adapter tạm khi còn đúng một đường production và các caller/test đã qua gate.

## 3. Đợt 1 — Chốt baseline và dọn phần có cùng trách nhiệm

**Mốc bàn giao.** Có baseline chạy lại được cho hai hợp đồng. Chụp output compile, EditorGen, snapshot, route, verdict, số spawn và manifest/artifact từ entrypoint hiện tại. Ghi rõ các field chỉ xuất hiện trong log hoặc đang được đọc ở nhiều package. Đây là dữ liệu đối chiếu cho adapter của các đợt sau. Đợt này giữ nguyên đường chạy và định dạng lưu trữ.

**Migrate.** Chia commit thành sửa tài liệu, gộp file và chia sẻ primitive I/O. Di chuyển định nghĩa trước, đổi call site sau khi làm rõ semantics. Giữ primitive copy khỏi quyền quyết định đường dẫn đích hoặc rollback của caller.

| File hiện tại                                                                                                | Thao tác                                                                                                                                                                         | Điều kiện                                                                                                                                                                                                         |
| ------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/wrapper/coordination.go`, `lock.go`                                                                | Chuyển `fullSlot` sang `lock.go`. Dọn file rỗng sau khi build                                                                                                                    | Giữ nguyên thứ tự lấy lock, loại lượt bị giới hạn, timeout và retry.                                                                                                                                              |
| `internal/wrapper/wire.go`, `msgaccess.go`                                                                   | Gộp phần alias và accessor nội bộ thành `message.go`. Chuyển `readFileBytes` tới nơi sở hữu I/O của wrapper nếu vẫn cần                                                          | Giữ schema nguồn trong `internal/compwire`. Cập nhật link tài liệu và phép sinh schema nếu tham chiếu đến file được đổi tên.                                                                                      |
| `internal/wrapper/mergeiso_scan.go`, `mergeiso_seed.go`                                                      | Chuyển `addedTypeSeedsFor` sang `mergeiso_seed.go`. Giữ phần scan và walker theo trách nhiệm hiện tại                                                                            | Thay vị trí định nghĩa. Các ca seed, owner và xung đột vẫn giữ assertions hiện có.                                                                                                                                |
| `internal/wrapper/runner.go`, `runner_exec_test.go`                                                          | Bỏ `delegateCapture` sau khi chuyển test sang `execRunner.Capture`                                                                                                               | Giữ phép thử helper process, exit code và stdout/stderr.                                                                                                                                                          |
| `internal/loader/sync.go`                                                                                    | Bỏ `verifyErr` nếu tìm toàn repo vẫn chỉ có định nghĩa                                                                                                                           | Giữ các lỗi và exit code mà CLI đang dùng.                                                                                                                                                                        |
| `internal/fixture/fixture.go`, `internal/spawn/spawn.go`, `internal/publish/publish.go`, `internal/pathutil` | Trích đúng primitive `copyPreserve` dùng chung khi đã chứng minh mode, mtime và lỗi tương đương                                                                                  | Kiểm trên Windows với file có sẵn, file chỉ đọc và nguồn thiếu. Giữ kiểm tra phạm vi đích, backup, symlink và rollback ở caller tương ứng. Nếu chưa đạt parity, giữ implementation riêng đến đợt xử lý caller đó. |
| `fixtures/README.md`, `docs/TESTING.md`, `docs/UPDATE-COMPILER.md`                                           | Gộp hướng dẫn sinh fixture vào `docs/TESTING.md`, sửa link rồi xóa thư mục chỉ còn README                                                                                        | Giữ chỉ dẫn `crafttool fixture`, `spawn`, cách dựng copy và phân biệt fixture với replay corpus.                                                                                                                  |
| `README.md`, `docs/README.md`, `docs/ARCHITECTURE.md`, `asar-patches/README.md`, `docs/SPEC-INVENTORY.md`    | Sửa link tới `fake-compiler/`, `wrapper/REFACTOR-NOTES.md`, đo lường và script Python cũ. Sửa mô tả trial đã promote theo `active.json`. Liệt kê G0–G5 và layout compact thực tế | Dẫn nguồn lịch sử về commit/tag hoặc vị trí hiện có. Sinh inventory tự động thuộc đợt 3 nếu phù hợp pipeline. Giữ các audit, release pin và dữ liệu tái lập.                                                      |

**Gate kỹ thuật.** Qua format, kiểm tra link và `git diff --check`. Chạy unit wrapper/pathutil/fixture/spawn/loader/publish và verify offline lẫn stock thật. Dùng test dry-run hiện có để xác nhận đường dẫn, file kết quả và hành vi copy. Nếu helper xuất hiện trong đường cài, chạy copy/backup trên Studio giả. Dùng hàng đợt 1 ở [ma trận replay và Publish](#9-ma-trận-nghiệm-thu-từng-đợt). Để kiểm danh sách output do tool sinh trước khi dọn, dùng `crafttool clean --dry-run`.

**Dừng hoặc revert** khi link mới gãy, hợp đồng copy thay đổi, route compile lệch baseline hoặc ASAR candidate khác hash khi nội dung không đổi.

## 4. Đợt 2 — Đưa hợp đồng compile vào Preview

**Mốc bàn giao.** `VerifiedCompileResult` thay thế đường truyền dữ liệu qua tuple và log ở Preview. Store nhận cặp đã được xác thực qua adapter Meta v4. Release và profile passthrough tiếp tục bypass luồng này. Giữ phần lớn code trong `internal/wrapper` khi chuyển caller. Chỉ đề xuất `internal/merge` hoặc `internal/graph` khi chúng có đầu vào độc lập và không cần lấy context, filesystem hoặc compiler process qua biến toàn cục.

1. **Bọc bộ ghi hiện tại trước khi đổi thuật toán.** Dùng `entry.go` và `merge_publish.go` để giới thiệu kết quả staging có kiểu. Trong `mergeiso.go`, ghi remap ở nơi tính ra nó. Đưa cùng dữ liệu qua `mergeiso_compile.go`, `stubserve.go` và `paralleliso.go`. Đối chiếu field typed với log cũ trong test. Chuyển `stageMergeSymbol` sang dùng dữ liệu typed, rồi bỏ đường đọc ngược map log. Giữ đúng một bộ ghi output đang hoạt động trong suốt cutover.
2. **Đưa HIT, rebind và full vào cùng hợp đồng.** Trong `serve.go` và `entry.go`, tạo ứng viên từ snapshot hoặc output full qua adapter theo route. Dùng `generation_validate.go` xác nhận provenance và binding trước khi cấp cặp verified. Chuyển điểm ghi Preview và điểm đóng dấu snapshot sang nhận cặp đó. Đối chiếu lỗi khi restore EditorGen, copy compiled, xác minh output hoặc ghi cache. Giữ route full của editor có thể thành công khi không đủ điều kiện store.
3. **Truyền context đã ghim.** Sửa `generation.go`, `registry.go`, `graphpair*.go`, `manifestphase.go`, `replication.go` và các caller merge/stage. Đọc identity một lần tại entry. Luồng con nhận profile, registry, seed và map theo generation bằng tham số rõ ràng. Bỏ từng lookup global khi route tương ứng đã có test. Giữ điểm kiểm drift sát bước ghi, chứng cứ schema/profile và kiểm owner.
4. **Đóng ranh giới wire và manifest.** `internal/compwire/wire.go` giữ schema và codec. Rà `schemas.go` và alias trong `message.go` sau đợt 1. Chuyển hằng số thuộc descriptor và accessor thực sự dùng chung. Kiểm round-trip, malformed input và unknown field với fixture từ `wrapper/wire_test.go`. Cho `manifest.go` sở hữu đọc/ghi có kiểu các field đã biết, `manifestphase.go` sở hữu thuật toán ghép. Giữ field chưa biết hoặc áp gate từ chối theo mức hỗ trợ. Dùng chung `graphwalk.go` cho cấu trúc cây, giữ canonical và negative controls độc lập với transform. Đối chiếu `internal/gen/declarations.go` với `stage_parse.go` và giữ tọa độ stub nếu gom lexer.
5. **Đóng ranh giới snapshot sau khi hành vi đã khớp.** Từ `wrapper/store.go` và `compact.go`, chuyển phần stage, park/rename, rollback và thao tác thư mục sang `internal/store`. Policy về integrity, eligibility, retry, prune theo project và Meta version thuộc wrapper. Giữ chứng cứ Meta v4, compact slots, legacy read, checksum, key, log, lock order và seal cặp output. Giữ `fakefc` có allocation drift và fixture sai. Dùng compiler thật làm đối chứng cuối cho mỗi route trong scope.

**Gate kỹ thuật.** Chạy corruption, unknown profile, drift, snapshot cũ, hai tiến trình tranh lock, prune theo project và lỗi ở từng bước restore/store. Kiểm một chuỗi nhiều lần sửa và hoàn tác để lộ drift tích lũy. Nếu đụng shard/runner, chạy A/B PVZ và xác nhận log thật sự đi qua parallel với kết quả canonical khớp tuần tự. Dùng hàng đợt 2 ở [ma trận replay và Publish](#9-ma-trận-nghiệm-thu-từng-đợt).

```powershell
go test ./internal/store ./internal/compwire ./internal/scunion ./cmd/fakefc -count=1
go test ./internal/wrapper -count=1 -v -run '^Test(ReleaseNeverServes|AgentIsolation|Compact.*|LoadMetaVersionGate|PruneSnapshots.*|Generation.*|HitRejectsLegacyMergeBindingBeforeRestore|RestoreServeStagingWithFakeCompilerDrift)$'
```

**Dừng hoặc revert** khi binding, route, số spawn, key, gate hoặc sự nhất quán cặp EditorGen/compiled đổi ngoài thay đổi đã được chấp thuận. Giữ working files và log để tái hiện. Quay lại candidate trước đợt và dùng cache đối chứng tương ứng.

### 4.1. Cold compile và parallelism sau khi chốt hợp đồng compile

Đọc [CC12.1–6](cc12/README.md) và [kế hoạch kiểm chứng](cc12/PLAN.md) trước khi triển khai. Lượt nghiên cứu đã đo PVZFCC gốc và DigAPet, xác nhận cache tree nội bộ và thử đường metadata. Mốc ba lượt bên dưới chỉ là smoke. Dùng các cặp xen kẽ theo CC12.6 để quyết định đầu tư.

Giữ mục parallelism của roadmap cũ thành một nhánh tối ưu riêng liên kết với đợt 2. Đợt 2 giữ hành vi và cờ hiện có, chốt cách đo và parity. Các thử nghiệm tăng tốc bên dưới có benchmark và commit riêng. Xem [đo parallel-iso trước đây](../INCREMENTAL-PARALLEL.md#đo-trên-pvz-ngày-15122026), [roadmap compiler](RC4-GENERIC-COMPILER-DESIGN.md#c7-m1-m2--giảm-công-việc-lặp) và [runbook đo build](../RUNBOOK-BUILD-MEASUREMENT.md).

| Trường hợp                                | Hiện tại                                                                                                                                                                                                                                                                                         | Việc còn đánh giá                                                                                                                                                                                                                                                                                                            |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Cold thật, chưa có baseline dùng được** | Wrapper chạy compiler thật trên toàn bộ đầu vào của invocation. Fingerprint đã có worker riêng. `--parallel` điều khiển nhánh incremental, nên đường full hiện tại không chia graph theo cờ đó. Audit binary 1.13.1 chưa tìm thấy cờ hoặc cơ chế song song cho các pass compile ở tầng ứng dụng. | Đo riêng chi phí compiler thật, hash, chờ/xếp hàng, chuẩn bị EditorGen, retry, xác thực và store. Tối ưu đúng đoạn chiếm thời gian. Nếu phần lớn wall time nằm bên trong compiler, thay đổi ở wrapper chỉ tác động tới phần ngoài process hoặc tránh các lượt full không cần thiết.                                          |
| **Full lặp hoặc fallback sau sửa code**   | Preview/Editor có cơ chế điều phối full. Planner, gate generation và store vẫn có thể dẫn tới full khi baseline thiếu, bị từ chối, chưa ghi được hoặc merge thất bại muộn.                                                                                                                       | Phân loại từng lần theo lý do thực tế. Xét cắt spawn trùng, cải thiện eligibility hoặc staging khi có bằng chứng. Cùng source chưa đủ để ghép hai invocation có symbol, mode, output hay side effect khác nhau.                                                                                                              |
| **Incremental parallel-iso**              | Cần snapshot hợp lệ và các cụm graph độc lập. Các worker dùng thư mục compiler riêng, sau đó merge về generation cha. Workload PVZ lịch sử hai nhóm cho trung vị 8,999 s với hai worker và 3,010 s tuần tự.                                                                                      | Giữ mặc định hiện tại. Đo lại trên edit nhỏ, edit lớn có nhóm rời và closure chồng lấn. Ghi shard thực sự chạy, startup/staging/parse lặp, merge/union/validate, CPU, I/O và peak memory. Chỉ mở rộng nếu nhanh hơn ngoài nhiễu đo và vẫn qua parity.                                                                        |
| **Thử chia cold thành nhiều process**     | Đây là nhánh nghiên cứu. Không có snapshot trước để neo merge về một generation. Compiler thật có thể cấp ID khác giữa các process vì thứ tự schedule.                                                                                                                                           | Chỉ thử trong fixture nếu tìm được một cách lập chung generation và chứng minh closure, layout output và binding. Trước khi bàn hiệu năng, phải đối chiếu full tươi và negative controls theo namespace, owner và declaration. Tách riêng kết quả PVZ có assembly với DigAPet graph-only. Release tiếp tục `release-direct`. |

**Gate đo cold.** Dùng bản sao cố định, cùng compiler/profile/argv và output tách riêng. Đo ít nhất ba lượt cho cold thật, warm HIT, edit body và ca fallback được tạo có chủ đích. Chọn fixture có hơn 100 `.fcg` nếu phù hợp và ghi thêm số `.fcc`, component và kích thước closure để giải thích khác biệt. Lấy `hashMs`, `projectWaitMs`, verdict và số spawn từ `shadow-log.jsonl`/`shadow-v2.jsonl` theo nơi trường được ghi. Đối chiếu process start/end, CPU và I/O từ `fc-compiler-perf.jsonl`; `compilerWallMs` hiện bao cả `prepRoot`, retry/backoff và cleanup, nên cần log tiến trình để tách phần compiler thật. Đo kiểm chứng/store riêng nếu cần. Dùng timeline EditorGen → Compile → Assets/Atlas → Scene để tách trễ do Alt+Tab hoặc phase kế tiếp. Báo trung vị và từng route, tách lần cần full vốn có khỏi lượt full phát sinh. Đánh giá mọi tối ưu trên replay PVZ/DigAPet, HIT sau merge và đường Publish ở mục 7.

## 5. Đợt 3 — Gộp source ASAR và dựng candidate có pin chung

**Mốc bàn giao.** `asar/` là nơi duy nhất chứa source spec, bootstrap, module runtime và harness. Build production stage `app.asar` và `_patchmods` cùng nhau, ghi pin local cho cả bộ qua `ReleaseCandidateManifest`. Dry-run dùng cùng recipe và dừng ở report. Verify đọc đúng artifact theo hash. Loader-only và custom giữ phạm vi riêng. Quyền cài lên Studio chuyển ở đợt 4.

**Migrate.** Gắn một build result có kiểu vào `buildCandidateInternal` trước khi đổi staging. Ghi nhận stock, spec order, leaves, replacement count và hash từ đường hiện tại. Chuyển `build` và `asar build --dry-run` sang cùng bước lập kế hoạch. So hai recipe trên fixture mà chỉ build một lần cho lệnh production. Chuyển loader-only sau khi đủ cổng riêng. Cuối cùng chuyển verify sang nhận candidate và reports từ pipeline chung. Verify có thể tự dựng một candidate trong thư mục test riêng khi gọi độc lập, rồi dùng đúng candidate đó cho hash check, COW và harness. Bỏ helper cũ sau khi parity trên stock thật đã được xác nhận.

### 5.1. Chuyển hai thư mục source về `asar/`

```text
asar/
  specs/       static specs, active order, signatures, allowlists, trials, superseded
  runtime/     manifest.json, modules, snippets bootstrap và type definitions
  tests/       harness đọc candidate, test runtime module và fixture synthetic
  tools/       công cụ WASM và profiling
```

1. Đóng băng một baseline đã biết tốt gồm stock, static recipe theo đúng thứ tự, runtime load order, byte của hai ASAR và inventory file `_patchmods`. Working tree có cả thử nghiệm chuyển patch sang runtime. Chốt rõ thử nghiệm nào thuộc baseline trước khi đo parity. `trial-atlas-sub` và các thử nghiệm khác giữ trạng thái hiện tại, loader mới chỉ được đưa vào baseline khi đã được chọn tường minh.
2. Tạo catalog chung để nối **feature → static spec/hook → runtime module/helper → harness**. Giữ `active.json` là nguồn thứ tự áp static. Giữ thứ tự/context module do runtime manifest quy định trong lượt di chuyển. `startup-cache` cần `loader` và `loader-protocol-hook`, `cache-uptodate` và `log-method-filters` cần `_proto-scan.js`. `warn-off` có cả static và runtime với vai trò riêng. Kiểm manifest và `loader` disposition dựa trên module thực sự được stage, context và hook yêu cầu. Từ chối module/helper thiếu, ID trùng, hoặc chọn spec deny-listed theo policy tương ứng.
3. Khi catalog và fixture đã qua, di chuyển nguyên nội dung source trong commit riêng. Chuyển `asar-patches/specs` sang `asar/specs`, `asar-loader/{manifest.json,modules,snippets,types}` sang `asar/runtime`, và hợp nhất `asar-patches/tests` cùng các test từ `asar-loader/tools` vào `asar/tests`. Đặt công cụ WASM dưới `asar/tools`, chuyển báo cáo lịch sử về `docs/history` kèm sửa link. Spec bootstrap sinh tự động đặt một chỗ dưới `asar/specs` và vẫn được kiểm bằng `loader gen-spec --check`. Cập nhật Go path defaults, `tsconfig.json`, workflow verify, `loader sync --source`, đường dẫn tool WASM của installer và tài liệu. Giữ CLI và layout đích `_patchmods/{manifest.json,modules/}`. Dọn hai thư mục nguồn cũ sau khi rà hết consumer, giữ nguyên đường dẫn artifact mà release pin cũ cần đọc.

| Cụm file                                                                                                                                       | Thay đổi dự kiến                                                                                                                                                                                                                                                                                                                                                                                                            |
| ---------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/cli/build.go`, `asar_build.go`, `asar_output.go`, `verify_asar.go`, `internal/loader/build.go`                                       | Chuyển staging, repack đối chứng, apply, kiểm thành phẩm và ghi candidate atomic vào `internal/asarbuild`. CLI giữ parse cờ và hiển thị. Loader-only giữ quy tắc chỉ nhận spec loader, containment và kiểm tra riêng. Dry-run dùng cùng pipeline đọc/validate, dừng trước khi ghi candidate hoặc extracted dir.                                                                                                             |
| `internal/specs/specs.go`, `chunk.go`, `anchorlint.go`, `dupscan*.go`, `signatures.go`, `asar-patches/specs/active.json`                       | Đọc một catalog theo ID từ root và `trials/` cùng spec loader do caller cung cấp. Active order là dữ liệu production. Từ chối ID trùng, thiếu hoặc deny-listed. Bỏ `buildFeatures` sau khi xác nhận đủ danh sách production, thứ tự và gate. Chính sách `--only`, `--exclude`, `--specs-dir` và `--strict-*` phải có test phân biệt production với chẩn đoán. Legacy fallback nếu cần thuộc custom mode có hợp đồng ghi rõ. |
| `verify_asar.go`, `accept.go`, `internal/accept/cow.go`, `asar-patches/tests/harnesses/_lib.js`                                                | Dùng chung resolver `chunk:`/`name:` và đường dẫn do build result trả về cho COW/harness. Thay tên `common~E.09b29c2c.js` trong đường chạy mặc định. Khai báo harness cần synthetic hay stock và spec/ứng viên cần kiểm. Một verify run dùng thư mục riêng, runner từ chối thiếu artifact thay vì vô tình tái dùng `out/asar/extracted`.                                                                                    |
| `asar-loader/snippets`, `modules`, `manifest.json`, `specs/loader.spec.json`, `asar-patches/specs/{trials,superseded}`, `asar-patches/reports` | Giữ file sinh bootstrap, runtime modules, spec độc lập, báo cáo và disposition. Hoãn đổi chỗ spec tới khi catalog/loader/harness dùng cùng định danh. Xóa một patch hoặc chuyển static sang loader là thay đổi hành vi thuộc kế hoạch ASAR riêng.                                                                                                                                                                           |

### 5.2. Sửa verify synthetic trước khi di chuyển file

Audit đã tái hiện hai điểm lỗi. Synthetic stock chứa `find` nhưng thiếu module span của stock thật, khiến strict signatures báo 23 disposition `stale`. Khi thử riêng apply, `name:editorview` không resolve vì generator đang dùng địa chỉ logic làm tên leaf và thiếu ánh xạ webpack. Presence check cũng đang đọc `entry.Path` trực tiếp làm đường dẫn file. Lượt audit còn thiếu Python chạy được trong môi trường, đây là điều kiện riêng của verify tổng. [Generator hiện tại](../../internal/loader/synthetic.go) · [Verify offline](../../internal/cli/verify.go) · [Chunk resolver](../../internal/specs/chunk.go)

- Tạo fixture với leaf vật lý `js/<name>.<hash>.js`, webpack runtime map tối thiểu cho `chunk:<id>` và đường dẫn nguyên văn cho file literal. Cho các selector cùng trỏ một leaf dùng dữ liệu fixture khai báo chung. Tạo anchor từ **tập spec đã chọn, theo thứ tự apply**. Dùng resolver production để kiểm resolve, exact count, repack và extract. Dùng đường dẫn leaf đã resolve do build result cung cấp cho presence check, COW và harness.
- Tách policy verify theo loại đầu vào. Synthetic kiểm pipeline, catalog, deny-list, selector, exact-count và presence trên fixture. Test nhỏ có webpack module span riêng kiểm các ca signature/duplicate có chủ đích. Strict signatures, duplicate scan và Node syntax check của **candidate production** vẫn chạy trên stock thật. Report liệt kê rõ gate nào đã chạy trên synthetic và gate nào cần stock. Synthetic fail phải hiện spec, selector hoặc gate gây lỗi, kèm nguyên nhân thay vì chỉ báo tên bước.
- Thay phân nhóm theo chuỗi `readExtracted` và `specs/trials/` bằng khai báo harness và đầu vào bắt buộc. Tách thư mục extract production/trial theo verify run. Thêm ca âm cho selector thiếu hoặc mơ hồ, anchor sai số lần, helper runtime thiếu và disposition trỏ module chưa được stage. `verify --skip-asar` phải qua synthetic candidate và nhóm harness offline, đồng thời liệt kê cổng stock còn chờ.

### 5.3. Stage và ghim bộ combined

Build stage `_patchmods` tại một đường dẫn quản lý được trong `out/` và tạo inventory theo đường dẫn tương đối cố định. Ghim SHA-256 và kích thước của `app.candidate.asar`, runtime `manifest.json`, từng module và helper đã stage. Ghi identity bộ combined từ ASAR hash và inventory `_patchmods` theo thứ tự ổn định. Giữ spec order và hash stock trong cùng release manifest. File `DISABLE` và dữ liệu local của người dùng thuộc đích cài. Verify phải đọc từng file từ staging, kiểm danh sách thiếu/thừa trong phạm vi managed và hash thực tế. Thử đổi riêng một byte của module/helper khi ASAR vẫn giữ nguyên để chứng minh gate từ chối cặp bị trộn. Loader-only có identity/variant riêng dành cho workflow hiện có.

**Gate kỹ thuật.** Chạy `asar validate`, generated loader-spec check, Node syntax/harness tests, `verify --skip-asar` và verify stock thật. So byte/hash ASAR, inventory/hash `_patchmods`, thứ tự spec, số thay thế và delta leaves với baseline. Kiểm production lẫn loader-only. Đổi tên chunk trên bản copy, thử neo lỗi, thiếu disposition và thiếu module. Dry-run giữ nguyên candidate/extracted đã có. Hoàn thành [gate Publish PVZ của đợt 3](#9-ma-trận-nghiệm-thu-từng-đợt) bằng đúng bộ artifact đã verify.

**Dừng hoặc revert** khi di chuyển source làm đổi byte ASAR hoặc payload runtime, tập spec production đổi, synthetic gate chưa qua, harness bị rơi khỏi suite, dry-run ghi file, hoặc gói Publish thiếu tài nguyên.

## 6. Đợt 4 — Cài và rollback bộ ASAR/runtime đã ghim

**Mốc bàn giao.** `install` và `crafttool publish` dùng chung candidate đã xác minh và một planner cho mọi `--what`. Planner có thể chạy dry-run trên cùng dữ liệu mà writer sẽ thực thi. `crafttool publish` là thao tác cài artifact vào Studio. **Publish trong Studio** là đường xuất bản game và có gate riêng.

1. **Chuyển reader trước.** Cho `internal/release/release.go` sở hữu model đọc/ghi phát triển từ đợt 3 và adapter pin legacy. Chuyển `internal/ops`, `internal/install` và `internal/publish` từng caller. Đối chiếu dữ liệu chuẩn hóa với kết quả reader cũ trên pin v2 và candidate local. Gom build wrapper trong `internal/cli/build.go` và `internal/spawn/spawn.go` sau khi đã giữ được mode/version/flags ở từng entrypoint. Cập nhật `-X` khi di chuyển package. Bỏ `Manifest.Raw` nếu không có consumer. Lưu local manifest cho candidate, giữ release pin cũ trong giai đoạn chuyển tiếp.
2. **Chuẩn hóa stock và layout release.** Dùng chung hàm tìm candidate path và nhận diện stock cho CLI, loader, install và verify. Đường production xác nhận stock và compiler thật theo pin. Đường fixture được truyền đầu vào riêng. Đối chiếu tên `fccompile_external(.real).exe` và máy chỉ có `fccompile` với khả năng hiện có. Điểm nào cần hỗ trợ layout mới phải có fixture và được xem như thay đổi hành vi riêng. Giữ precedence của config/CLI/env qua `runtimecfg`.
3. **Đưa planner vào dry-run trước.** `publish.go` chuẩn bị toàn bộ wrapper, ASAR và patchmods theo `--what`, gồm source/target, hash, trạng thái process, backup và dự kiến copy. `install.go` gọi build, so pin và kiểm profile WASM trước khi trao plan thực thi. Cô lập callback Node profiler theo Studio đích. So nội dung plan với dry-run cũ trên fixture, rồi chuyển `Execute` sang cùng plan. Xác minh lại các input/đích quan trọng sát lúc ghi, kiểm hash sau áp và phục hồi những mục đã thay nếu gặp lỗi. Ghi rõ phần nào đã khôi phục được nếu rollback cũng lỗi. Giữ quyền thay live trong một writer. Rà cả đường `loader sync` có quyền live để giữ hành vi CLI mà vẫn đi qua cùng cơ chế preflight và ghi đối với file được quản lý.
4. **Chốt và rollback.** Giữ `crafttool install`, `publish --what`, `--local-manifest`, `--studio-dir` và semantics dry-run hiện có. Lưu manifest và hash của wrapper, ASAR, module loader và rollback set. Lượt cập nhật pin dùng một diff artifact riêng. So ASAR byte với baseline cùng stock. Với Go binary, ghi lại khác hash do layout build hoặc symbol sau refactor, rồi xác nhận parity và pin mới trên cùng toolchain. Không đánh giá đúng/sai của wrapper chỉ bằng việc hash khác.

### 6.1. Quy tắc cài và rollback cho pin chung

- Với pin combined mới, writer lấy `app.asar` và `_patchmods` từ staging đã kiểm, bỏ đường sync trực tiếp từ source trong lệnh cài production. Dry-run in candidate identity, hash và kế hoạch apply/backup tại đích. `--what all` và `--what loader` kiểm cả bộ combined trước khi ghi. `--what asar` chỉ được thay riêng ASAR nếu payload `_patchmods` đang cài đã khớp pin của candidate mới. Khi lệch, từ chối trước khi ghi và chỉ ra cần cài cả bộ. `--what wrapper` giữ phạm vi wrapper. Pin cũ vẫn đọc được theo hợp đồng legacy, ghi rõ mức chứng cứ khi pin chưa có digest runtime.
- Trước khi apply, xác minh đủ inventory và hash, backup ASAR và các file runtime do tool quản lý cùng một phiên cài. Ghi nhận file được thêm hoặc bị thay/xóa để rollback chính xác. Giữ `DISABLE` và file ngoài phạm vi quản lý. Sau apply, đọc lại và xác nhận identity của bộ đã cài. Khi lỗi giữa thay ASAR và sync module, khôi phục cả bộ trước khi báo thất bại. Nếu khôi phục cũng lỗi, báo chính xác mục chưa khôi phục và đường dẫn bộ backup. `DISABLE` tắt module runtime. Rollback toàn candidate còn cần ASAR của cùng bản phục hồi.
- Tách local candidate pin, release pin được duyệt và kết quả Publish. Promote đúng identity đã chạy replay và Publish, giữ manifest/feature list và artifact checksums trong diff riêng. Chỉ riêng việc qua hash check hay đọc được manifest chưa xác nhận gói game chạy đúng.

**Gate kỹ thuật.** `go test ./internal/install ./internal/publish ./internal/release ./internal/loader ./internal/cli -count=1`, verify offline và stock thật. Chụp trạng thái Studio giả trước/sau dry-run. Thử mọi `--what`, pin sai, ASAR đúng nhưng runtime sai, thiếu helper, Studio/compiler đang mở, file đích bị khóa và lỗi giữa ASAR và sync. Đối chiếu hash ASAR/runtime sau rollback và sau retry. Kiểm config, cờ mặc định và help. Test `Execute` chỉ ghi vào fixture. Hoàn thành [gate Publish PVZ của đợt 4](#9-ma-trận-nghiệm-thu-từng-đợt) trên đúng bộ đã cài từ pin chung.

**Dừng hoặc revert** khi dry-run ghi live, pin của artifact không khớp, giao dịch bỏ dở làm bản cài mất một phần hoặc gói Publish khác baseline về dependency, tài nguyên hay route đã cam kết.

## 7. Lệnh và tiêu chí kiểm chứng

### 7.1. Gate chung

Chạy từ gốc repo trong phiên PowerShell dành cho bộ verify. Mỗi lệnh phải có exit code `0`, trừ các ca negative có kỳ vọng riêng. CI hiện dùng `--skip-asar`. Với cổng local cần stock, kiểm phần `SKIPPED` và xác nhận thật sự có kết quả build, hash check và harness stock. `RESULT: ALL PASS` đi kèm skip ASAR chỉ xác nhận phần đã chạy.

```powershell
git diff --check
npm run format:check
npm run typecheck
go run ./cmd/crafttool verify --skip-asar

# Dùng đường dẫn stock nguyên gốc, đã đối chiếu SHA với release pin.
$env:CRAFTLAND_STOCK_ASAR = $stockAsar
go run ./cmd/crafttool verify
```

Nếu đợt đổi layout package, kiểm các hardcode trong `verify_coverage.go`, schema doc generator, `-ldflags -X`, test staging/overlay, glob harness, workflow Windows, docs và link trước khi chốt. Chạy verify với pin ASAR đã biết cho refactor giữ parity. Lỗi hash trên stock đúng là kết quả cần điều tra, không sửa pin để làm qua gate.

### 7.2. PVZ và DigAPet với compiler thật

Đặt `$pvz` và `$dig` tới các bản sao ổn định. `$realCompiler` trỏ tới compiler thật có profile đã review, thường là `fccompile_external.real.exe`. Chạy bộ test ở một phiên PowerShell riêng với verify chung. Chỉ đặt `FC_TEST_PVZ_EDITORGEN` khi cần thay fixture thiếu binding bằng một bản EditorGen đã kiểm cùng project, UIDSeed và skeleton. Ghi lại nguồn và hash fixture dùng để người khác lặp lại được.

```powershell
$env:FC_TEST_COMPILER = $realCompiler
$env:FC_TEST_PROJECT = $pvz
$env:FC_GRAPH_PROJECT = $dig
go test ./internal/wrapper -count=1 -timeout 25m -v -run '^Test(ReplayToolchain|ReplayCompilerSchema|ReplayCorpus|CleanGraphOnlySnapshot|PVZCleanReplication)$'

# Tùy đợt, kiểm thêm snapshot Studio đã ngừng ghi.
$env:FC_TEST_FULL = Join-Path $pvz 'Temp/UGCLanguage/compiled'
$env:FC_GRAPH_ROOT = Join-Path $dig 'Temp/UGCLanguage'
go test ./internal/wrapper -count=1 -v -run '^Test(ReplicationProofPVZ|GraphOnlySnapshot)$'

# Khi thay đổi shard hoặc cách dựng invocation parallel.
$env:FC_BENCH_PROJECT = $pvz
go test ./internal/wrapper -count=1 -timeout 25m -v -run '^TestProjectParallelAB$'
```

| Ca phải xuất hiện trong log                 | Kỳ vọng qua gate                                                                                                                                                                                                                                                                                 |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| PVZ `full-full` và `negative`               | Canonical khớp giữa hai full. Ca sai PropID có thật nhưng sai owner và các mutation ở những domain được corpus phủ bị phát hiện.                                                                                                                                                                 |
| PVZ `inventory` và `teleport`               | Incremental có verdict `PASS`, đối chiếu bằng full compile tươi từ cùng edit. Kiểm graph giữ nguyên, manifest/dependency, replication và binding theo owner.                                                                                                                                     |
| PVZ `teleport-symbol-regen`                 | `EResKeyPrefab` thực sự đổi ID trước merge. Serve trả output dùng đúng EditorGen đã publish, snapshot seal giữ generation cha, HIT kế tiếp khôi phục cùng cặp dữ liệu, byte của output đã seal giữ nguyên và không spawn compiler. [E2E trong repo](../../internal/wrapper/replay_serve_test.go) |
| DigAPet `full-full`, `negative`, `comment`  | Với fixture chỉ có graph, cold hợp lệ, edit đi đường graph-only đã ghi trong corpus, restore đúng seal, HIT không spawn. Không đòi merge assembly trên project graph-only.                                                                                                                       |
| Chủ động làm hỏng snapshot hoặc đổi profile | Guard từ chối hoặc bypass đúng verdict baseline. Giữ ca fallback được chủ động tạo riêng với ca dự kiến HIT/merge.                                                                                                                                                                               |

Log phải có các subtest yêu cầu, không skip vì thiếu biến môi trường hoặc thiếu fixture. So PropID theo **owner và declaration**. Với type, event, enum, signature, return, parameter và resource key, so theo namespace và binding mà corpus hỗ trợ. Compiler có thể phân bổ số khác giữa hai full, vì vậy full đối chứng so canonical, còn HIT khôi phục cùng generation phải khớp byte. Oracle hiện có giới hạn với hoán vị nhất quán cả nhóm ID vô danh. Kết luận qua gate áp dụng cho các ca và role đã được kiểm chứng. Xem [corpus](../../internal/wrapper/testdata/replay.json) và [thiết kế oracle](RC4-GENERIC-COMPILER-DESIGN.md#7-replay-corpus-và-điều-kiện-phát-hành).

### 7.3. ASAR và dry-run

```powershell
go run ./cmd/crafttool asar validate
go run ./cmd/crafttool loader gen-spec --check
go test ./internal/cli -count=1 -v -run '^Test(AsarBuildDefaultDryRunLoadsReleaseSpecs|BuildCandidateRenamedChunkHashes|EnforceAuxSpecGates.*)$'
go run ./cmd/crafttool asar build --base $stockAsar --dry-run --strict-dupes --strict-anchors --strict-signatures
go run ./cmd/crafttool verify
```

Khi kiểm actual build/publish local, dùng `crafttool build --mode serve --local-manifest` để sinh artifact và manifest ứng viên. Sau đó so plan với `crafttool publish --what all --local-manifest --studio-dir $studioFixture`, mặc định dry-run. Dùng instance hoặc fixture riêng với cấu hình stock đúng. Kiểm `crafttool install` dry-run với pin tương ứng và output local. `--execute` chỉ dùng trong testcase với Studio giả hoặc ở bước thử nghiệm live đã được phép riêng.

### 7.4. Publish trong Studio và kiểm tra package Release

Đợt 3 xác minh candidate sau khi gộp source và đổi builder. Đợt 4 xác minh đúng payload do installer ghi từ pin chung, rồi kiểm rollback trên instance thử nghiệm. Trước từng lượt Publish, ghi candidate identity, hash `app.asar`, hash runtime manifest và inventory `_patchmods` đã cài. Xác nhận runtime thực sự áp thay đổi cần test bằng log hoặc hành vi. Một dòng `ready` mới chỉ báo bootstrap đã chạy. Check `DISABLE` ở lượt riêng để xác nhận runtime có thể tắt và các spec tĩnh vẫn theo recipe.

1. Chuẩn bị bản copy PVZ có đầy đủ seed, sàn, shop và prefab cây. Dùng cùng source, target/platform và trạng thái cache cho baseline đã biết tốt và candidate. Ghi hash stock/candidate, cấu hình profiler và cửa sổ log của từng lượt. Preview ở PVZ và DigAPet theo chuỗi cold có chủ đích, sửa `.fcg`, build lại, rồi Run lại không sửa. Kiểm sự nhất quán suffix trên dữ liệu Preview đã ghi ổn định theo [runbook](../acceptance/RUNBOOK.md), và kiểm log FE/GameView không có spam `UGCAPIGetReplicationData`, thiếu resource hoặc missing-script mới.
2. Thử import sprite và xác nhận `.meta` được tạo tự động. Mở lại bản copy, kiểm audio/terrain và các dấu hiệu reimport so với baseline trước khi Publish. Thực hiện Build để Publish và xuất gói ở môi trường thử nghiệm được phép. Chờ output ổn định. Xác nhận log release đi `release-direct` và Preview cache có sẵn không tham gia quyết định output Release. Kiểm `Temp/Release` và gói xuất. `crafttool accept packages --compare` so `Cache/packages` và atlas, dùng làm tín hiệu cache. Đối chiếu scene, prefab, dependency material/texture, animation và platform packages bằng `crafttool audit --zip` cùng inventory Release. Giải trình diff metadata hoặc ID generation. Mất dependency, file hoặc binding là fail dù Build trả exit `0`.
3. Chạy gói PVZ trên client đã chọn. Kiểm sàn, seed và shop hiển thị vật liệu/texture, prefab cây chạy animation, scene vào được, và PlayerTeleport/Inventory hoạt động trong gameplay. Ghi ảnh hoặc video cùng log tương ứng. Chạy DigAPet ở Preview và so Publish nếu có gói baseline phù hợp. Khi thiếu môi trường Publish, đánh dấu phần này chờ nghiệm thu và giữ kết quả offline nguyên trạng.

```powershell
# Baseline sau Build để Publish trên bản copy đã biết tốt.
go run ./cmd/crafttool accept packages --project $pvzBaseline --all-atlas-files --snapshot $cacheBaselineJson
# Candidate sau Build để Publish trên bản copy tương ứng.
go run ./cmd/crafttool accept packages --project $pvzCandidate --all-atlas-files --compare $cacheBaselineJson
go run ./cmd/crafttool accept logs --project $pvzCandidate --log $candidateFeLog
go run ./cmd/crafttool audit --zip $candidateZip $pvzCandidate
```

`accept packages --compare` trả `1` khi có diff. Xem danh sách thêm, bớt và đổi file trước khi kết luận. Đọc dữ liệu Release và gói xuất ở từng lượt để xác nhận những asset hoặc dependency nằm ngoài inventory của hai công cụ.

## 8. Cách cutover và rollback

| Đợt | Đường hiện tại và điểm chuyển                                                                       | Bằng chứng để bỏ đường cũ                                                                                                                                          | Cách lui                                                                                                                                            |
| --- | --------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Giữ ba entrypoint, chụp hành vi từ code hiện tại, rồi dịch chuyển phần có chung trách nhiệm         | Danh sách file gộp/dọn, link còn đúng, unit của primitive và baseline chạy lại được                                                                                | Revert từng commit dọn. Dùng đúng build và fixture baseline.                                                                                        |
| 2   | Tuple/map log và context global → adapter theo route → `VerifiedCompileResult` → một writer Preview | Producer có provenance rõ, gate từ chối dữ liệu xấu, HIT/merge/full và snapshot legacy khớp với quyền phục vụ trước đó. Không còn đường data đi từ log vào writer. | Quay về writer/entry trước chuyển đổi. Chạy lại với snapshot đối chứng tương thích. Giữ candidate lỗi để kiểm file và lock, tránh sửa tay metadata. |
| 3   | Builder và loader-only rời → catalog và recipe chung → `asar/` → bộ ASAR/runtime đã stage và verify | Synthetic qua gate. Trên cùng stock, byte ASAR và payload runtime khớp baseline. Harness dùng artifact của đúng verify run.                                        | Quay recipe/writer cũ, phục hồi cả bộ candidate/manifest từ trước đợt. Giữ release pin đã biết tốt.                                                 |
| 4   | Sync `_patchmods` từ source → đọc bộ đã ghim → planner chung → một writer cài đặt                   | Dry-run/execute cùng plan. Sai riêng ASAR hoặc runtime đều bị từ chối. Fault injection phục hồi đúng bộ và retry qua gate.                                         | Dùng backup ASAR/module theo cùng phiên cài và đối chiếu identity trước khi mở Studio.                                                              |

Giữ trạng thái nghiệm thu theo candidate cụ thể. Khi bản source, recipe hoặc môi trường Publish đổi, tạo báo cáo mới gắn với đúng revision và hashes. Các thay đổi đang thử trong working tree không tự trở thành phần của baseline hoặc của candidate refactor.

## 9. Ma trận nghiệm thu từng đợt

Mỗi đợt chạy gate chung và corpus compiler thật ở mục 7, sau đó ghi kết quả Publish riêng. Các bài đánh giá sau là tiêu chí nghiệm thu candidate khi triển khai, không yêu cầu deploy trong lượt viết kế hoạch. Tách trạng thái **qua offline**, **qua live** và **chờ live**. Thêm một lượt Publish trên bản test có thể được phép riêng, không suy từ replay qua gate đó.

| Đợt                                  | Replay PVZ và DigAPet                                                                                                                                                                                                                                  | Gate Publish trong Studio                                                                                                                                                                                                                                        | Bằng chứng đặc thù                                                                                                                                     |
| ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **1 · Baseline và dọn**              | Chạy trước/sau trên cùng fixture. PVZ có `inventory`, `teleport`, `teleport-symbol-regen` và full đối chứng. DigAPet có full, graph-only `comment`, restore và HIT. So verdict, binding và số compiler spawn.                                          | Chụp gói PVZ baseline rồi xuất lại bằng candidate trên cùng source/platform. Kiểm log `release-direct`, inventory `Temp/Release` và dependency trên gói thật. Với DigAPet, giữ Preview ổn định, và lưu đối chứng Publish nếu có fixture Release.                 | Link/test helper, `verify` stock thật, ASAR hash giữ nguyên và installer dry-run nếu chạm primitive copy.                                              |
| **2 · Hợp đồng compile**             | PVZ merge với `EResKeyPrefab` đổi số, đối chiếu full tươi, seal đúng generation cha và HIT tiếp theo khớp byte, không spawn. DigAPet kiểm graph-only, restore và HIT trên snapshot cũ tương thích. Cả hai chạy negative controls và chuỗi edit/revert. | Làm ấm Preview cache trước khi Publish PVZ. Log phải đi `release-direct` và không dùng hay ghi snapshot Preview cho lượt Release. So gói và material/texture/animation với baseline. Nếu có fixture Publish DigAPet, chạy cùng ca cache ấm và so gói graph-only. | Kết quả fault injection, kiểm owner/namespace và khi nào một lượt full được phép lưu snapshot. Parallel parity khi chạm shard.                         |
| **3 · Gộp source và dựng candidate** | Chạy lại corpus PVZ/DigAPet bằng wrapper và cấu hình đi cùng candidate. PVZ giữ merge/HIT, DigAPet giữ graph-only/restore/HIT. Liên kết replay với hash của bộ candidate.                                                                              | A/B trên cùng PVZ source và target. Xác nhận ASAR/runtime đúng bộ, smoke `DISABLE`, import `.meta` và audio/terrain khi mở lại. Publish qua `release-direct`, so gói thật và chạy client kiểm scene, material, texture và animation.                             | Synthetic qua gate. ASAR production/loader-only và runtime inventory khớp baseline. Thử đổi một module với ASAR giữ nguyên và xác nhận verify từ chối. |
| **4 · Cài đặt và rollback**          | Chạy replay với wrapper đã ghim. Sau apply, smoke PVZ/DigAPet và so hash live. Sau rollback, xác nhận Studio chạy lại bằng bộ trước đợt.                                                                                                               | Publish PVZ trên đúng bộ installer vừa ghi, so package Release và chạy client kiểm seed/sàn/shop, animation prefab, Inventory/PlayerTeleport. Gắn log và gói xuất với candidate identity. Chỉ promote pin sau khi qua gate.                                      | Dry-run giữ nguyên đích. ASAR/runtime bị trộn bị từ chối. Lỗi giữa apply được kiểm bằng recovery hash rồi retry trên fixture.                          |

Gate chung cho DigAPet gồm replay và smoke Preview. Nếu chưa có gói Publish DigAPet hợp lệ cùng target, ghi **chưa kiểm Publish DigAPet** với lý do. Không diễn giải đó là qua Publish. Nếu bản phát hành yêu cầu xác nhận Publish riêng cho DigAPet, giữ gate đó chờ fixture và lượt thật. PVZ phải có gói Publish đối chứng và kết quả live trước khi đánh dấu candidate qua nghiệm thu Publish.

**Ngoài phạm vi cấu trúc.** Đổi thuật toán cấp/remap ID, xóa khả năng đọc snapshot legacy, CAS/dedup mới, bật mặc định parallel, bật WarmHeavyUIs, tăng số patch production hoặc chuyển thêm patch sang loader cần quyết định và phép đo riêng. Các tác vụ này có thể đánh giá sau khi ranh giới ổn định.
