# �v���O�C���Ɣz�z�ꎮ

> **�\���Ɋւ��锻�f**�F[ADR-0032](../plan/adr/0032-composition-kernel-replacement.md)�͌_�񒆐S�̍���������܂��B�㑱��[ADR-0043](../plan/adr/0043-target-native-artifacts-without-tei-host.md)�ɂ��ATEI�Ǝ��̋���Host�̍\�z�͑O�񂩂�O��܂����B���̕����̌Œ肳�ꂽ`CapabilityKind`�A������Plugin���s�E�Œ�@�\�A`Host`�Ƃ����������͌��s�����E�Q�ƌo�H�̐���ł��B
>
> `internal/composition/`�̎����A���ׂĂ̐��ʕ��ɕK�{�̖{�Ԏ��s��ՂƂ݂͂Ȃ��܂���B�����̌����E����p�E���ʓ`�d�̌��؏؋��́A���̐ڑ��͈͂Ɍ����ėL���ł��B


TEI�ł́A�v���O�C����Ɩ���̈Ӗ���\���ŏ��P�ʂƂ͂����A**�@�\�̎�����z�z����P��**�Ƃ��Ĉ����܂��B

�v���O�C���̎��������ƍœK�����������Ƃ��́A[Target�ʂ̎����E�œK���v���i2026-11�A�݌v���j](../plan/design/PLUGIN_REALIZATION_AND_OPTIMIZATION_REQUIREMENTS_2026-11.md)��Q�Ƃ��܂��BContract/Provider�I��A����Artifact�A���s����Authority�A���\�����ʁX�Ɋm�F���A�������E�����s�̒�Ă���sRuntime�̕ۏ؂Ƃ݂Ȃ��܂���B

> **���O��Ԃ̐݌v���i2026-10-26�j**�F�\�񃋁[�g��`tei.*`�Ƃ��A`tei.std.*`�E`tei.experimental.*`�E`tei.contrib.*`���ʂ���Ă�[�݌v���](../plan/design/PLUGIN_NAMESPACE_AND_OPTIONAL_COMPOSITION_2026-10.md)�ɐ������Ă��܂��B����͌��s��`std.*`��`tei.migration.*`�̎���ID��ύX�����񍐂ł͂���܂���B����ID�ALock�AConsumer�̈ڍs�͖����{�ŁA�_��E���J�����̐��{�͈�������#951�EADR-0032�̋��E�ɏ]���܂��B

## ���ʎq�𕪂���

���̎O�̎��ʎq�́A���ꂼ��قȂ��̂�\���܂��B

- �Ɩ���̈Ӗ�����ʂ���l�B��F`sales.order`
- �@�\����ʂ���l�B��F`migration.atlas`
- �v���O�C���̃p�b�P�[�W����ʂ���l�B��F`tei.migration.atlas`

���ł́A�K�v�ȋ@�\�Ƃ��̎�����Ή��t���܂��B�Ɩ����f���ɓ���̃p�b�P�[�W���𖄂ߍ��ނ��Ƃ͂��܂���B

## �v���O�C���̎�����Œ肷��

�����v������v���O�C����z�z�ꎮ�ɂ��āA�݊����̂��郁�W���[�o�[�W�������������I�т܂��B�v���O�C���̎����Œ���ɂ́A�����ȃo�[�W�����ƋL�q���̏ƍ��l��L�^���܂��B

�J�����Ɩ{�Ԋ��ŁA�Ӑ}�����ʂ̎������I�΂�邱�Ƃ�h���܂��B

�����Œ��񂪒�߂�̂́A���s���ɗ��p����v���O�C���ł��B�\�[�X����č\�z����ۂɕK�v�ȓ��͂܂ŁA�������ɂ܂Ƃ߂܂���B

�����̌`��2�ł́A�v���O�C���̃o�[�W�����A�L�q���̏ƍ��l�A�K�v�ɉ����Đ��ʕ��̏ƍ��l��Œ肵�܂��B�\�[�X����\�z�������s�p�̎�����̗p����ꍇ�́A���m�ȍ\�z�v��̏ƍ��l������Œ���ɒǉ����A�\�z�����ǐՂł���`��3�ֈڍs���܂��B

�\�z�v��Ɋ܂܂��\�[�X�ꎮ�A�\�z��A�ˑ��֌W�A�����̏ڍׂ�`BuildArtifactLock`���Ɏc���܂��B���s���̎����Œ���ɂ�`buildPlanFingerprint`��`artifactDigest`��������A�I�������������g�p�����\�z����܂ŒǐՂł���悤�ɂ��܂��B�����̘_���I�ȃv���O�C�������������I�Ȑ��ʕ�����L���Ă�A�e�v���O�C���̍\�z�v��̏ƍ��l�͕ێ����܂��B

�`��2�Ƃ̓ǂݎ��݊����͈ێ����܂��B�`��3�ֈڍs���������ŁA�\�z����̂Ȃ������v���O�C���܂Ŏ��ȍ\�z�ς݂Ƃ݂͂Ȃ��܂���B

## ���p����@�\�̉��

���݂̍\�����؂ł́A�f�[�^�x�[�X�̐ڑ��A�ڍs�A�z���̎��s�A��Ԃ̊ϑ��A���؍����̎擾�ASQL�̉�͂Ȃǂɗp����@�\�̒񋟎�����A�����I�ɑI�т܂��B

��₪������Ȃ��ꍇ��A�����D��x�̌�₪��������ꍇ�́A�����őI�΂��G���[�Ƃ��܂��B

��������͈͂́A�����錾���錋�ѕt���i�z�����s�E��Ԋϑ��E���؍����E�f�[�^�x�[�X�C���X�^���X�E�ڍs�E�@�\�j���ƂɌ��܂�܂��B���̂���**���̋@�\�́A���� `editor.sql_analysis` ������\�͂Ɠ˂����킹�Ă��܂�**�B`editor.database_workbench` �͊��m�̋@�\�Ƃ��Ď󗝂���܂����A�Ή�����\�͂������Ă�f�f�͏o�܂���B���̍���[���s�L�^](../plan/evidence/FEATURE_SELECTION_CHECK_ASYMMETRY_2026-11-08/README.md)�ɂ���܂��B������L���邩�ǂ����͖����ł��B

## �z�z�ꎮ

�z�z�ꎮ�́A�݊����̂���v���O�C���̗v����܂Ƃ߂邽�߂̒P�ʂł��B�z�z�ꎮ���̂�̂�A�Ӗ���������j�̐V�����T�O��ʂɂ͂��܂���B

�z�z�ꎮ��v���O�C���̘_���I�Ȏ��ʎq��A�����I�Ȑ��ʕ��A�v���Z�X�AWasm���W���[���̒P�ʂƈ�v������K�v�͂���܂���B��̎��s��������ʕ��ɕ����̃v���O�C��������܂Ƃ߂���A��̐��ʕ��𕡐��̘_���I�ȃv���O�C������Q�Ƃ�����ł���\����ۂ��܂��B

���s�悲�Ƃ̔z�z�`�Ԃł́A�Ӗ���@�\�̎��ʁA�o�[�W�����A�Œ肳�ꂽ�\���A�o����ۂ��܂��B���̂����ŁA���g�p�����̏��O�A�Ώۊ������ɒ񋟂���Runtime�E���C�u�����̗��p�A���ʕ��̏d���r���A�ÓI�����N�AWasm�ւ̓����A�K�v���̓ǂݍ��݂Ȃǂ�I�ׂ�\����ڎw���܂��B

������܂Ƃ߂Ă�A�v���O�C���Ԃ̘_���I�ȋ��E�͎c��܂��B�f�f���ʁA���؍����A�ύX�̉e���A�����ɂ��ẮA�œK�������̃v���O�C����@�\�܂ŒǐՂł���K�v������܂��B

## SQL Dialect Plugin

`internal/database/sqlgen` �́A�f�[�^�x�[�X���Ƃ�SQL��������ʌ_��ֈڐA����Q�Ǝ����ł��B

### ���p���@

- `DialectRegistry` から `postgres` / `sqlite` を取得できます。**`mysql` は既定の registry には登録されません** — `internal/database/sqlgen/mysql` に adapter は在りますが、`NewDialectRegistry` が選ぶのは PostgreSQL と SQLite だけで、MySQL を使うには呼出し側が `Register` する必要があります（`SampleMySQLPlugin.Register` がその形を示します）。移行SQLの描画も PostgreSQL 以外を明示的に拒否します（#2561）。**この文は `TestTheDefaultRegistryRegistersExactlyPostgresAndSQLite` が機械で照合します。**
- 各 adapter は `PlaceholderStyle` / `PhysicalType` / `Select` / `Insert` / `Update` / `Delete` を提供し、アプリケーションは具象SQLに依存せずに実行計画を組み立てられます。

### �g�����@

1. `internal/database/sqlgen/<dialect>/<dialect>.go` ��������A`Dialect` �C���^�t�F�[�X�𖞂����܂��B
2. `DialectRegistry.Register(name, dialect)` �Œǉ����܂��B����API�̕ύX�͕s�v�ł��B

## �r���h�ƃZ���t�r���h

�v���O�C���̋L�q����TEI�Œ�`�ł��邱�ƂƁA�v���O�C���̎������̂�̂�TEI�ōč\�z�ł��邱�Ƃ͕ʂł��B

���s��`artifact`�ł́A�����������ʕ��̏ƍ��l�A�����A�o����L�q�ł��܂��B�������A���ꂾ���ł͍\�z�Ɏg�����\�[�X�A�\�z��A�ˑ��֌W�A���s��A��������|�W�g������Č��ł��܂���B

�v���O�C���̎��ȍ\�z�ł́A���̌o�H��Ɨ������\�z�_��Ƃ��Ĉ����܂��B

```text
�v���O�C�� / �����̃\�[�X
  -> �\�z�ɕK�v�ȓ���
  -> �\�z��iBuilder�j
  -> �\�z�̌��؍����iBuild Evidence�j
  -> ���ʕ�
  -> �v���O�C���̎����Œ���iPlugin Lock�j
  -> ���s���iRuntime�j
```

���s���ɕK�v�Ȉˑ��֌W�ƁA�\�z���ɕK�v�Ȉˑ��֌W������܂��B�R���p�C���A������A�J���p�̓���Ȃǂ�`requires plugin`�ɍ����A���s���ɕs�v�Ȉˑ��֌W�܂Ŏc���݌v�ɂ͂��܂���B

���ȍ\�z�͎O�̒i�K�ɕ����ĕ]�����܂��B

- SB-1�FTEI�̃\�[�X����v���O�C���̃p�b�P�[�W��č\�z�ł���
- SB-2�F�v���O�C���̎��s�p���ʕ���č\�z�ł���
- SB-3�F�����\�z�p�̊���������TEI���g�̍\�z�����A���̍\�z��ōč\�z���Ď�����m���߂���

�����\�z�Ɏg������������B���܂���B���̎��ʏ��ƐM���̋��E��\�z�̌��؍����Ɏc���܂��B

TEI�Ŏ��������v���O�C����D�悵�ĎQ�Ǝ���ɂ��܂����AGo�ARust�AJavaScript�AWebAssembly�Ȃǂɂ�������F�߂܂��B���ꂲ�Ƃɕʂ̃v���O�C�����f�����炸�A�\�z��ւ̐ڑ����i��؂�ւ��āA�����\�[�X�E�\�z�E���ʕ��̌_���g���܂��B

�\�z�ɐ����������ƁA���ʕ���󗝍ς݂̃v���O�C���̎����Œ���֍̗p�ł��邱�ƁA���s���ɋ@�\��Ăяo���邱�Ƃ́A���ꂼ��قȂ錠���Ɋ�Â��܂��B�\�z�̐�����A�̗p�̏��F����s����������ꂽ���ƂƂ݂Ȃ��܂���B

### SB-1�p�b�P�[�W�\�z�̓��͂̎󗝌_��

�v���O�C���̋L�q���ɂ́A`provides`�A`requires`�A`externalRequirements`�A`runtime.args`�A�@�\���Ƃ�`actions`�E`observations`�E`evidence`�E`databaseProviders`�E`migrationTools`�E`features`�E`permissions`�Ƃ����A��̂Ƃ��ɏȗ������z�񂪂���܂��BGo�̎����ł́A����炪nil�ł��̔z��ł�A�����L�q���A�����ƍ��l�A�����p�b�P�[�W�̃o�C�g��ɂȂ�܂��B

TEI�ŏ������\�z��i`plugin-package-v1.transform.json`�j�́A���͂�JSON�Ɍ���鍀�ڂ̗L���Ə�������̂܂܎g���ċL�q���̏ƍ��l��Čv�Z���A�\�z�v��̒l�Əƍ����܂��B���̂��߁A���̂Ƃ��舵���܂��B

- �󗝂�����͂́A��̔z���Ȃ��AGo��`json.Marshal`�Ɠ������ڏ��ŏ�������̂ł��BGo�̌o�H�́Anil�A��̔z��A�ȗ��̂����ꂩ�������o�C�g���o���܂��B
- `"provides":[]`�̂悤�ɋ�̔z��𖾎��������͂́A��̏\�ꍀ�ڂ̂ǂ�ɂ��Ă�A�ƍ��l�̕s��v�i`assert-equal failed`�j�ŋ��ۂ��܂��B�o�͍͂���܂���B
- ���ڏ��������قȂ���͂�A�������R�ŋ��ۂ��܂��B
- �����̕s��v��A�\�z�킪�ق��ĕ␳���邱�Ƃ͂���܂���B

��̔z���Ȃ��ėp�̉��Z�𑫂��ĈӖ��𑵂�����@�́A�����_�ł͍̂�܂���B�Œ肳�ꂽ�Z���t�r���h�̎��s�G���W���́A���m�̉��Z����s�O�ɋ��ۂ��܂��B�܂��A�\�z��̃\�[�X�����������ƁA���̃\�[�X�̏ƍ��l�ƁA�ߋ���SB-3�̌��؍������w���\�z�킪�ς�邽�߂ł��B�K�v�ɂȂ����ꍇ�́A�V�����v���t�@�C���܂��͎��s�G���W���̔łɑ����������K���Ƃ��āA���ł̌��؂�ۂ����܂ܓ������܂��B���̐��K���͂܂��������Ă��܂���B�󗝁E���ۂ̑Ή��́A`internal/plugin/transform/plugin_empty_array_input_matrix_test.go`������̂܂܌Œ肵�Ă��܂��B

���s�ł��錟�ؗ�ƁA���݊m�F�ł��Ă���͈͂�[�v���O�C���̎��ȍ\�z�̎Q�Ǝ���](../reference/plugin-self-build/README.md)��Q�Ƃ��Ă��������B

### �R�}���h������s����

��̌o�H��`tei self-build`�ň�x�������s���A���̎��s������ϑ���������JSON�Ŏ󂯎��܂��B�܂�`tei self-build -h`�Ŏ��ۂ̕��@����Ă��������B

```bash
tei self-build \
  -workspace <workspace> \
  -intent-file <�錾.json> \
  -build-catalog <catalog.json> \
  -build-catalog-digest sha256:<catalog��digest> \
  -build-source-root <�錾��source�Q�Ƃ������鍪> \
  -child <�\�z��̎��s��> \
  -child-arg '["-plan","<plan.json>"]' \
  -state <�u��state> \
  -output <���ʕ��̃p�X>
```

�v��̓��o�͓�o�H����A**�Ăю肪���w��������������**�g���܂��Bresolver child��N������`-intent-resolver`���Acatalog�𖼎w������TEI���g������`-build-catalog`�E`-build-catalog-digest`�E`-build-source-root`��3�_�Z�b�g�ł��B�����͎w��ł��܂���B

**�ǂ��炩����͕K�{�ł��B** �ǂ����n���Ȃ��ƁA���s��`ok:false`�E�I���R�[�h1�ŏI���A`l2b.unmet`�̐擪��`no plan was derived for this attempt`�ɂȂ�܂��i�����j�B�錾�͂����Ă�A��������v��𓱂���i���������߂ł��B

`-strong`�́A�Č��̊m�F��L���ɂ��A**in-process�o�H�icatalog 3�_�Z�b�g�j��v��**���܂��B�o�H��������**�I���R�[�h2**�ŋ��ۂ��AJSON���|�[�g��o���܂���i�����j�B**�݌v������4.34�́u`-strong`�͍̂�Ȃ��v�ƋL�^���Ă���A�����ƐH������Ă��܂�**�i[�݌v](../plan/design/SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md)�̓��߂̒ǋL��Q�Ɓj�B`-strong`��n���Ȃ��Ă�Acatalog�𖼎w������Γ��ڂ�build�͊���ő���܂��i��4.30�j�B

`-expected-plan-fingerprint`��n���ƁA���o�����v���`planFingerprint`�����̒l�ƈ�v���邱�Ƃ�v���ł��܂��B**�茳�ɕʌo�H�œ����v�悪����A���̌v��ł����\�z�������Ƃ�**�Ɏg���܂��B

��v���Ȃ��Ƃ��́A���s��**�I���R�[�h2**�Ŏ~�܂�A`error.code`��`SELF_BUILD_PLAN_MISMATCH`�A`error.message`��`the plan derived in this process differs from the caller-declared expectation`�ɂȂ�܂��i�����j�B**���̏ꍇ`l2b`�̗��͏o�͂���܂���**??�\�z�̊ϑ��܂Ői��ł��Ȃ����߂ł��B

`-build-catalog`��n���ƁA**���ڂ̍\�z������ōs���܂�**�i`-rebuild-check=false`�Œf��܂��j�B���̐��ʕ��������o�C�g��ɂȂ����Ƃ������A���̌v�悪���̐��ʕ��𐶂񂾂Ƃ����ϑ����������܂��B

�o�͂̂����A���̒i�K�̎咣��S���͎̂��̗��ł��B

| �� | �Ӗ� |
| --- | --- |
| `l2b.claimed` | �܂̏����**���ׂ�**���������Ƃ�����`true` |
| `l2b.unmet` | �������Ȃ����������**���ׂ�**�񋓂��� |
| `l2b.boundary` | ���̎咣��**�����Ă��Ȃ�����** |

`qualified`�͏��`false`�ł��B**�\�z�������������ƁA�󗝂��ꂽ���ƁA���s�����𓾂����Ƃ͕�**�ł���A`l2b.claimed`��`true`�ł�󗝂�Ӗ����܂���B���f�̒��g��[���ȍ\�z�̍ē���_��](../plan/design/SELF_BUILD_REENTRY_CONTRACT_SB0C_2026-11.md)��Q�Ƃ��Ă��������B

�ϑ������̂�`linux/amd64`�inative�j�E`windows/amd64`�E`linux/arm64`�iqemu�ɂ��G�~�����[�V�����j�ł��B**`arm64`�͎��@�ł͂Ȃ��G�~�����[�V�����ł���A`l2b.claimed=true`�ɓ��B���邱�Ƃ�������Ă��܂�**�i[�L�^](../plan/evidence/TEI_GO_SELF_BUILD_ARM64_L2B_CHAIN_2026-11-10.md)�j�B**`darwin`�͖��ϑ��ł�**�imacOS�̎��s���������j�B

### �z�z���ꂽ�p�b�P�[�W��󂯎��O�Ɋm���߂�

`plugin-package-verify`�́A**�茳�ɂ�����o�C�g�񂪐��K��SB-1�p�b�P�[�W��**������ϑ����܂��B�󂯎����JSON��MaterializePluginPackage��������`������̂Ɠ������K�o�C�g�񂩁Amanifest���錾����w�䂪�����̒�`�ƈ�v���邩�A�Ăю肪���Ɏ����Ă�����Ғl�ƈ�v���邩��A���̏��Ŋm���߂܂��B

```bash
tei plugin-package-verify \
  -package <�p�b�P�[�W�̃p�X> \
  -expected-build-plan-fingerprint <�˗����Ɏ󂯎�����l> \
  -expected-definition-fingerprint <�˗����Ɏ󂯎�����l> \
  -expected-artifact-digest sha256:<�p�b�P�[�W��digest>
```

���ʂ�`verified`�E`findings[]`�E`checked[]`�E`deferred[]`�E`notEstablished[]`�ŕԂ�܂��B**�p�b�P�[�W���̂����ۂ���Ă�I���R�[�h��0**�ł��B�o�C�g��͓ǂ߂āA���̓�e����ۂ����Ƃ����ϑ�������ł��B`ok:true`��`verified:false`�𕪂��ēǂ݁A`findings[].code`�i`PACKAGE_*`�j�ŗ��R�𔻕ʂ��܂��B`expected-*`��n�����̂Ƀo�C�g�񂪐�ɋ��ۂ��ꂽ�ꍇ�A���̊��Ғl��`checked[]`�ł͂Ȃ�`deferred[]`�ɍڂ�܂��B**�m���߂Ă��Ȃ����Ғl��A�m���߂��悤�Ɉ����܂���B**

`notEstablished[]`�́A���̃R�}���h��**�����Ă��Ȃ�����**�𖈉�񋓂��܂��B�����_�ł́A�\�z�����s���ꂽ���ƁA�\��Source�Ǝ�Build���͂̑Ή��A���J�E�o���APublisher�̏����A�_��̈Ӗ��I�ȓK���AConsumer�̗̍p�A���s�����A�����E�L�����̂������܂݂܂���B`verified:true`�́u�����̎��i����v�Ƃ����Ӗ��ł͂���܂���B

�ˑ��֌W�Ɣł̌݊��́A���̃R�}���h�ł͉�����܂���B�p�b�P�[�W��`requires`�͐錾�Ƃ��Č��ʂɎʂ������ł��B���ۂɑI�ׂ邩��`tei plugin-resolve`��`tei plugin-plan`�̊����̉�����ʂŊm�F���Ă��������B**���̓������Ȃ�����**���A�z�z���̎󂯎��Ǝ��s���I���ʂ̎��i�Ƃ��ĕۂ��E�ł��B

### �z�z���ꂽ�p�b�P�[�W��A�����̊��֓����ł��邩�m���߂�

�o�C�g�񂪐��K�ł�A���̃p�b�P�[�W������̊��֓����ł���Ƃ͌���܂���B`plugin-package-adoption`�́A**���̃p�b�P�[�W��Catalog�֑������������Resolver���܂�������邩**�ƁA**�������̃p�b�P�[�W�̐錾���錠������ɕt�^���Ă��邩**��A�ǎ���p�ŕԂ��܂��B

```bash
tei plugin-package-adoption \
  -package <�p�b�P�[�W�̃p�X> \
  -workspace <��Ɨ̈�> \
  -environment development
```

���ʂ�`verification`��`adoption`��**�ʁX�̗�**�ŕԂ�܂��B`verification`�͏��`plugin-package-verify`�Ɠ����o�C�g��̊ϑ��A`adoption`�͓����ۂ̔���ł��B**����̐^�U�l�ւ܂Ƃ߂܂���B** �o�C�g�񂪐��K��`verified:true`�ł�A`adoption.adoptable`��`false`�ɂȂ邱�Ƃ͂���܂��B

`adoption.blockers[]`�͎���`ADOPTION_*`�̕����l�ŗ��R��Ԃ��܂��B

| �R�[�h | �Ӗ� |
| --- | --- |
| `ADOPTION_PACKAGE_REFUSED` | �o�C�g�񂪌��؂�ʂ�Ȃ������̂ŁA���̒�`���牽������Ȃ� |
| `ADOPTION_PACKAGE_ALREADY_DECLARED` | ����ID�E�ł�����Catalog�ɂ���B�ǂ����̂邩�͂��̌��������߂Ȃ� |
| `ADOPTION_ENVIRONMENT_DOES_NOT_SELECT` | ��������ID��I��ł��Ȃ��B�p�b�P�[�W�𑫂��Ă����ς��Ȃ� |
| `ADOPTION_MAJOR_INCOMPATIBLE` | �����v�����郁�W���[�ƃp�b�P�[�W�̔ł�����Ȃ� |
| `ADOPTION_DEPENDENCY_UNRESOLVED` | �ˑ��̌�₪������Ȃ� |
| `ADOPTION_DEPENDENCY_CYCLE` | �ˑ����z���Ă��� |
| `ADOPTION_TRANSITIVE_INCOMPATIBLE` | ���ړI�Ȉˑ����A���Ɋm�肵���ʂ̃��W���[�ƏՓ˂��� |
| `ADOPTION_REQUIREMENT_INVALID` | �ˑ��錾���̂�̂��s�� |
| `ADOPTION_PERMISSION_NOT_GRANTED` | �錾��������������t�^���Ă��Ȃ� |
| `ADOPTION_RUNTIME_UNSUPPORTED` | �錾�������s���������Host������Ȃ� |

Resolver���Ԃ������ۂ�`blockers[].resolverCode`��**���̂܂�**���ׂ܂��B�����ۂ̌�b�Ɖ���̌�b��������A�ǂ������������܂���B

`adoption.notChecked[]`�́A���̃R�}���h��**���ׂĂ��Ȃ�**�͈͂𖈉�񋓂��܂��B�����_�ł�`provider-binding-coverage`�iDatabase Instance�EFeature�EExecutor�EProvider�̌��ѕt���j��`workspace-declaration`��܂݂܂��B**�O�҂�Workspace���؂̋K���ł���A�����ōē��o����Ƒ��̋K���G���W���ɂȂ邽�߁A�Ӑ}�I�ɕ]�����܂���B** ���ۂɃv���O�C����Workspace�֐錾���A`tei validate`�Ŋm�F���Ă��������B

`adoption.notEstablished[]`�́A`build-execution`�E`publication-or-origin`�E`publisher-signature`�E`contract-conformance`�E`consumer-adoption`�E`runtime-authority`�E`install-or-enable`�𖈉񋓂��܂��B`adoptable:true`�́u�����ł��錩���݂�����v�ł���A**���������E�L���������E���s��������A�̂�����ł����܂���B**

## ���s���̈���

�ʃv���Z�X�œ��삷��v���O�C���ɂ́A�����Œ��񂾂��łȂ��A���s���A�����̑Ή��t���A�u�����̐ݒ�A�����̗��p���A���s�Ǘ��҂̏��L���Ɛ���m�F�Ȃǂ̋��E��K�p���܂��B

�ʃv���Z�X�ł̎��s�͎��������̈�ł���A�v���O�C�������������Ńv���Z�X�������K�v�ɂȂ�킯�ł͂���܂���B�u���E�U�Ȃǃv���Z�X���s���ł��Ȃ����ł́A�g���݁E�����N�ςݎ����A�u���E�U�Ή���WebAssembly�AJavaScript�ɂ����s���Ƃ̘A�g�ȂǁA���̎��s��ŗ��p�ł��������I�ׂ�K�v������܂��B���s�悪�K�v�Ƃ���@�\�𖞂����Ȃ��ꍇ�́A�ʕ����ֈÖقɐ؂�ւ��ĈӖ���ς��܂���B�\�z�⏀�����m�F�̒i�K�ŁA������܂��͔�Ή��Ƃ��Ĉ����܂��B

�ėp�I�ȋ@�\�_���A�v���P�[�V�����̎��s��ՂŎg���ꍇ��A�����̑I��@�\���̂�̂ɂ͎��s������^���܂���B�Q�Ǝ���ł́A�ėp�I�Ȓ񋟎���������̊��v��ɂ���@�\�֖����I�ɑΉ��t���A���ۂ̌ďo���͖{�ԗp���s��Ղ̓o�^�@�\�֖߂��܂��B���̍\���ɂ���āA�ėp�I�Ȍďo��������s���A�����̗��p���A���ʕ��̌��؁A�u�����Ȃǂ̊����̋��E��I��ł��Ȃ����Ƃ���؂��Ă��܂��B

���̐ڑ��͈ڍs�p�̎Q�Ǝ���ł���A�{�Ԋ���`CapabilityKind`��u����������̂ł͂���܂���B�܂��A�{�Ԃ̎��s��Ղ��Ԃ��ďo���̗����A�ėp�I�Ȍďo���̋��ʂ̌��؍����Ƃ��ēn���d�g�݂͖��m��ł��B

�ėp�I�ȋ@�\�̌ďo������ۂ̒ʐM��i�֍ڂ���ۂ�A�v���Z�X�Ԃ̒ʐM�K�����ׂĂ̎����ɋ��ʂ���o�C�i���K��Ƃ͂��܂���B�ۑ�`ISSUE-000086`�̎Q�Ǝ���ł́A�����̃v���Z�X�N���@�\�ƁA�����������[�J����HTTP�ʐM�Ƃ�����̕�����p���܂��B�ǂ���ł�A�_��A�񋟎����A���s��A�f�[�^�`���̎��ʂ�ʐM��i����Ɨ����ĕۂĂ邩�m�F���Ă��܂��B

�ʐM�@�\���v����̎��ʏ�����̂܂܌����̍����Ƃ��Ȃ��悤�A�������Ƃ�㗬��`TransportDispatchPlan`�Ƒ��M���̎��ʏ���ƍ����܂��B��v���Ȃ��ꍇ�́A�v���Z�X�N����HTTP���M�̑O�ɒ�~���܂��B��̋L�^�ɂ͌v��̏ƍ��l��c���܂��B�������A�v�悻�̂�̂�@�\�̏���������s�����̍����Ƃ͂��܂���B

���s�̃v���Z�X�Ԃ̗v���E�����ł́A�ŏ�ʂ̎��ʏ��Ƃ��ď]����`CapabilityKind`��`CapabilityID`��O��Ƃ��Ă��܂��BHTTP�ɂ��Q�Ǝ���ɂ�{�ԗp���s��Ղ̌����͂���܂���B�㗬�ŋ@�\��I����A���s������m�F���Ă���v��𓱏o�����A�̏�����A�܂����؂��Ă��܂���B���̂��߁A�ėp�I�ȋ@�\��{�Ԃ̒ʐM�@�\�֓����ł����Ƃ݂͂Ȃ��܂���B

�ڂ�����[���S���ƐM���̋��E](security.md)��Q�Ƃ��Ă��������B


### �ł�؂�ւ���O�ɁA�����ς�邩�m���߂�

�V�����ł̃p�b�P�[�W���ɓ���Ă�A�؂�ւ��Ă悢���͕ʂ̖₢�ł��B`plugin-package-switch`�́A**���݂̃p�b�P�[�W����Ώۂ̃p�b�P�[�W�֊���ڂ����牽���ς�邩**��A�ǎ���p�ŕԂ��܂��B�����̃o�C�g�����؂��������ŁA�Ώۑ�������̓����ی����֒ʂ��A�錾�̍�������ׂ܂��B

```bash
tei plugin-package-switch \
  -current <���݂̃p�b�P�[�W> \
  -target <�Ώۂ̃p�b�P�[�W> \
  -workspace <��Ɨ̈�> \
  -environment development
```

���ʂ�`current`�E`target`�i�e�o�C�g��̊ϑ��j�E`targetAdoption`�i�����ہj�E`switch`�i�����j��**�ʁX�̗�**�ł��B`switch.switchable`�͍����̔���ł���A�ؑւ���s�����Ӗ��ł͂���܂���B

`switch.findings[]`��`SWITCH_*`�̕���12�l�Ŏ�����Ԃ��܂��B`blocking`��`true`�̂�̂͐ؑւ�~�߂鎖���A`false`�̂�̂͋L�^���ׂ������ł��B

| �R�[�h | �Ӗ� | �~�߂邩 |
| --- | --- | --- |
| `SWITCH_CURRENT_REFUSED` | ���݂̃p�b�P�[�W�����؂�ʂ�Ȃ��B��r�̊���s�� | �͂� |
| `SWITCH_TARGET_REFUSED` | �Ώۂ̃p�b�P�[�W�����؂�ʂ�Ȃ��B�M���ł���ؑ֐悪���� | �͂� |
| `SWITCH_SAME_BYTES` | ��̃p�b�P�[�W�������o�C�g��B�؂�ւ���悪���� | �͂� |
| `SWITCH_IDENTITY_CHANGED` | �ʂ̃v���O�C����w���Ă���B�ł̐ؑւł͂Ȃ� | �͂� |
| `SWITCH_TARGET_NOT_ADOPTABLE` | �Ώۂ���̊��֓����ł��Ȃ��i���R��`targetAdoption.blockers[]`�j | �͂� |
| `SWITCH_CAPABILITY_LOST` | ���ݔł��񋟂��A�Ώ۔ł��񋟂��Ȃ��@�\������ | �͂� |
| `SWITCH_PERMISSION_ADDED` | �Ώ۔ł��V���ɗv�����錠�������� | ������ |
| `SWITCH_DEPENDENCY_CHANGED` | ���s���̈ˑ��錾���ς�� | ������ |
| `SWITCH_PROVIDER_CHANGED` | �@�\�̒񋟌��̐錾���ς�� | ������ |
| `SWITCH_RESTART_REQUIRED` | �g�ݍ��ݎ�����Host�ċN���܂ŗL���ɂȂ�Ȃ� | ������ |
| `SWITCH_REGENERATION_REQUIRED` | �\�z���͂��������̂ōĐ�����v�� | ������ |
| `SWITCH_DOWNGRADE` | �Ώۂ����ݔł��O�̔łł��� | ������ |

`switch.rollback`�́A**���ݔł֖߂��Ƃ��ɉ����c�邩**�𕪂��ĕԂ��܂��B`declarationReversible`�͐錾�̐����Ŗ߂��邱�Ƃ���������܂��B`capabilitiesLostOnRollback[]`�͑Ώ۔ł��ǉ�����@�\�ł���A�߂��Ǝ����܂��B`rollback.notChecked[]`�́A�Ώ۔ł��������񂾃f�[�^�A�K�p�����ڍs�A�N�������O����p�ł���A**���̓��e����͊ϑ��ł��Ȃ����ߔ��肵�܂���**�B

**�ؑւ́A�ؑւ̑O��Ői�s���̏������ǂ���̔łŊ������邩����߂܂���**�i#6075�j�B�K�p�ς݂̈ڍs��߂��邩����߂܂���i#6076�j�B�ǂ����`switch.notEstablished[]`�ɍڂ�܂��B`switchable:true`�́u�錾�Ɖ���̐����Őؑւ�W���鎖����������Ȃ������v�ł���A�ؑւ���s�����E�ċN�������E�߂���A�̂�����ł����܂���B


### �̗p����O�ɁA�����錾����Ă��邩��T��

�O����҂̃v���O�C����܂߁A�ǂ̃v���O�C��������錾���Ă��邩��T��������`plugin-catalog-search`�ł��B**�T���̂͐錾�ł���A���̊��őI�΂�邩�ł͂���܂���B** �I���`plugin-resolve`�A�ύX�v���`plugin-plan`�̐Ӗ��̂܂܂ł��B

```bash
tei plugin-catalog-search -workspace <��Ɨ̈�>
tei plugin-catalog-search -workspace <��Ɨ̈�> -capability-kind database-provider
tei plugin-catalog-search -workspace <��Ɨ̈�> -database-provider postgres -runtime builtin
tei plugin-catalog-search -workspace <��Ɨ̈�> -requires-plugin tei.database.postgres
tei plugin-catalog-search -workspace <��Ɨ̈�> -term executor -catalog-limit 5
```

�I�ׂ����͎��̂Ƃ���ł��B�w�肵������͂��ׂē����ɖ�������̂������Ԃ�܂��i�a�W���ł͂���܂���j�B

| ��� | �Ӗ� |
| --- | --- |
| `-plugin` | �v���O�C��ID�̊��S��v |
| `-version` | �ł̊��S��v |
| `-capability-kind` / `-capability-id` | ���̋@�\��ʁ^ID��錾���Ă��� |
| `-plugin-feature` | ���̊��@�\��錾���Ă��� |
| `-database-provider` | ����DB�񋟌���錾���Ă��� |
| `-permission-kind` | ���̎�ʂ̌�����錾���Ă��� |
| `-runtime` | ���̎��s������錾���Ă��� |
| `-requires-plugin` | ����ID�ւ̈ˑ���錾���Ă��� |
| `-term` | �v���O�C��ID�Ƌ@�\ID�ɑ΂���啶�����������ʂ��Ȃ�������v |
| `-catalog-limit` | �Ԃ������̏�� |

`matches[]`�̊e�s��`id`�E`version`�E`runtime`�E`artifactBound`�E`capabilities[]`�E`requires[]`�E`external[]`�E`permissions[]`�E`providesFeatures[]`�E`providesDatabaseProviders[]`������܂��B**�錾�𕽒R��������̂ŁA�󗝂�I��ł͂���܂���B**

`catalog-limit`�Ő؂����ꍇ��A`totalMatched`�͐؂�O�̈�v������ۂ��A`omitted`���Ԃ��Ȃ���������������܂��B**�ł�S�̂Ɠǂ݈Ⴆ�Ȃ��悤�ɂ��邽�߂ł��B** ��v0���͐��������ł���A���s�ł͂���܂���BWorkspace�������Ȃ����������ł��B

`notEstablished[]`�́A���̌����������Ă��Ȃ����Ɓi���I��E�ˑ�����E�񋟌��̔핢�E�\�z�E���J�E�����E�K���E�̗p�E���s�����E�����j�𖈉�񋓂��܂��B


## 外部で作ったプラグインを渡す・受け取る

TEIの外でプラグインを作る作者と、それを受け取る利用者の手順を、**同じ五つの入口**で揃えます。どれも読取り専用で、結果は許可ではありません。

### 作者側：渡す前に自分で確かめる

1. **宣言を書く。** `plugin <id> v<major>.<minor>.<patch> { ... }` に`runtime`・`provides`・`requires plugin <id> ^<major>`を書きます。IDは`tei.contrib.*`など、自分が所有すると宣言できる範囲にします。
2. **`tei validate -workspace <自分の作業領域>`を通す。** 宣言の誤りはここで出ます。
3. **パッケージを作る。** SB-1の構築経路（`tei self-build`）で作った成果物、または同じ正規形で作ったシリアライズが対象です。
4. **`tei plugin-package-verify -package <自分のパッケージ>`で読み直す。** `verified:true`でも、`notEstablished[]`に並ぶ「構築の実行」「Source対応」「公開・署名」「契約の意味適合」「実行権限」「導入」は**まだ確かめていません**。作者が保証できるのは、渡すバイト列が正規形であることだけです。
5. **`-expected-*`を添えて渡す。** 受け取る側が同じ期待値で照合できるよう、BuildPlan指紋・定義指紋・バイトのdigestを添えます。

### 利用者側：受け取ってから導入するまで

1. **`tei plugin-package-verify`** で、受け取ったバイト列が正規形か、宣言する指紋が同梱定義と合うか、作者の期待値と合うかを確かめます。拒否は終了コード0の`ok:true`＋`verified:false`で返るので、`findings[].code`を読みます。
2. **`tei plugin-package-adoption -environment <自分の環境>`** で、その環境へ足したときに既存のResolverがまだ解決するか、権限が既に付与されているかを見ます。`ADOPTION_*`が止める理由です。**`notChecked[]`の`provider-binding-coverage`は`tei validate`の責務**なので、実際にWorkspaceへ宣言して確認します。
3. **`tei plugin-package-switch`** で、いま使っている版から切り替えると何が変わるかを見ます。機能の喪失は止める理由、権限の追加・依存の変化・再起動・再生成は記録する理由です。`rollback`は戻したときに何が残るかを示します。
4. **`tei validate`** で、宣言したうえでWorkspace全体の整合を確かめます。ここで初めて提供元の被覆が判定されます。
5. **`tei plugin-plan -action update`** で、変更計画を得ます。**計画は適用ではありません。** 適用は別の適格操作です。

### 五つが言わないこと

五つの入口は、どれも**実行権限を発行しません**。署名の検証、実Build入力との対応、公開・readback、契約の意味的な適合、Consumerの採用、実行権限、導入・有効化は、それぞれ別のOwner（#2589・#1104・#1105・#2604・#951・#2044 S2〜S5）に属します。**`verified:true`・`adoptable:true`・`switchable:true`は、これらの資格の代わりになりません。**

入口の分担と語彙の境界は[プラグイン管理の共通契約 §11](../plan/design/PLUGIN_MANAGEMENT_CONTRACT_2026-11.md)に定めています。


### 四つの段を一度に確かめる（適合性レポート）

ここまでの入口を一つずつ呼ぶ代わりに、**この一つのパッケージが、この環境で、宣言どおり使えるか**を段の順で返す入口が`plugin-package-conformance`です。新しい規則は足さず、既にある投影を順に呼んで並べるだけです。

```bash
tei plugin-package-conformance \
  -package <パッケージのパス> \
  -workspace <作業領域> \
  -environment development
# 版を切り替える場合は、比較の基準になる現在のパッケージも渡す
tei plugin-package-conformance \
  -package <新しいパッケージ> -current <現在のパッケージ> \
  -workspace <作業領域> -environment development
```

`stages[]`は次の順で返ります。**上から読み、最初に`failed`になった段を直します。** それが`firstFailure`です。

| 段 | 確かめること | 拒否コードの出所 |
| --- | --- | --- |
| `bytes` | 正規のSB-1直列化か、指紋が同梱定義と合うか | `PACKAGE_*` |
| `declaration` | 宣言と依存が、このCatalogで解決するか | `ADOPTION_*`のうち宣言・解決に関するもの |
| `environment` | この環境が選んでいるか、権限を付与しているか | `ADOPTION_*`のうち選択・権限に関するもの |
| `comparison` | 現在のパッケージから切り替えると機能を失わないか | `SWITCH_*`のうち止めるもの |

**各段の`verdict`は`passed`・`failed`・`not-attempted`・`not-applicable`のいずれかです。** 認められなかった段より下は**導出しません**。バイト列が拒否されたら`declaration`と`environment`は`not-attempted`になり、`notChecked[]`に名前が残ります。現在のパッケージを渡さなければ`comparison`は`not-applicable`です。**空の成功応答を「全部確かめた」と読ませないための区別です。**

`codes[]`は既存の語彙をそのまま持ちます。**第五の拒否語彙を作らないこと**が、入口を増やしても語彙が増えない境界です。`notEstablished[]`は合成した投影の天井の和集合で、公開・署名・意味適合・採用・実行権限・導入を含みます。


### 依存の閉包を、導入前に全部見る

`plugin-package-adoption`は「この環境で解決するか」を答え、最初の拒否で歩みを止めます。導入を決める前に**足りない依存を全部知りたい**ときは`plugin-dependency-closure`を使います。

```bash
tei plugin-dependency-closure -package <パッケージのパス> -workspace <作業領域>
```

結果は`closure.nodes[]`に、そのパッケージが宣言する依存の閉包を**幅優先の順**で返します。各行は次の欄を持ちます。

| 欄 | 意味 |
| --- | --- |
| `plugin` / `major` | 要求しているIDとメジャー |
| `state` | `satisfied`／`missing`／`ambiguous`／`incompatible`／`cycle`／`invalid` |
| `version` | Catalogが選んだ版（選ばれた場合） |
| `requiredBy` | その要求を宣言したプラグイン（直接の要求なら空） |
| `depth` | 根からの距離。1が直接の依存 |
| `resolverCode` | 拒否したときのResolver自身のコード |
| `message` | Resolver自身の文言（書き換えない） |

**版の選択は既存Resolverの`resolvePlugin`をそのまま使います。** 第二の選択アルゴリズムを作らず、ここで選ばれた版は環境解決でも同じ版が選ばれます。この入口が足すのは**歩み方**だけです。Resolverは最初の拒否でエラーを返しますが、導入を決める読み手には**満たされない要求をすべて同時に**見せる必要があります。

`state`が`incompatible`の行は、別の経路が先に同じIDの版を確定したため、この要求のメジャーを満たせないことを示します。`message`が確定済みの版を名指しします。`cycle`は循環、`ambiguous`は同じIDと版の宣言が複数ある状態です。

`missing[]`はCatalogに存在しないIDの一覧です。**`complete:true`は「宣言された閉包がこのCatalogで満たされた」という意味だけ**で、環境選択・提供元の被覆・公開・署名・適合・実行権限の資格ではありません。`notEstablished[]`にその天井を毎回列挙します。

パッケージのバイト列が拒否された場合、閉包は歩きません。結果は`closure`を持たず、`reason`で理由を示します。**拒否されたバイト列から依存を読まない**ためです。
