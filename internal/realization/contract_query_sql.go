package realization

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/query"
)

// sqlRealizationKind is the label every SQL-form error and report entry uses.
// It names the form, not the Query, so a caller can tell which realization
// declaration was rejected.
const sqlRealizationKind = "Contract Query SQL realization"

// ContractQueryInputParameterMappingは、Contract QueryのSemantic input名を
// native SQL realizationが利用する物理parameter名へ明示的に対応付ける。
//
// input名とparameter名が同じ場合でも、この対応は省略しない。Driverやprovider adapterが
// 名前の一致から暗黙に接続することを防ぐためである。
type ContractQueryInputParameterMapping struct {
	Input     core.LocalName `json:"input"`
	Parameter string         `json:"parameter"`
	Nullable  bool           `json:"nullable,omitempty"`
	// Initial is an optional, screen-level starting value for this input.
	//
	// It is a Draft extension (#6070): the generator has no path from a
	// browse pattern's Filter to the native SQL reader it emits, so this
	// declaration travels with the input mapping the reader already carries.
	// It supplies a value to a GET form only. The Query still decides whether
	// the input may be omitted and how SQL compares a submitted value.
	Initial *ContractQueryInputInitial `json:"initial,omitempty"`
}

// ContractQueryInputInitial describes a date initial value derived from two
// environment-owned Settings: DateSetting minus SubtractionSetting days.
//
// This is a deliberately small, unadopted Draft contract. The setting names
// are declared in a settings sheet; the values belong to the deployment and
// are read when the generated server starts. It is not an expression language,
// and it creates no new Query evaluation or SQL comparison.
type ContractQueryInputInitial struct {
	DateSetting         string `json:"dateSetting"`
	SubtractDaysSetting string `json:"subtractDaysSetting"`
}

// ContractQuerySQLRealizationは、一つのDatabase-owned Contract Queryをnative SQLで実現するための
// provider固有情報を保持する。Query signatureやSemantic Relationとは別の層に置き、物理SQL、
// parameter名、raw result列名をCanonicalな業務意味へ持ち込まない。
type ContractQuerySQLRealization struct {
	Target        ContractQueryTarget                  `json:"target"`
	Provider      environment.DatabaseProvider         `json:"provider"`
	Source        string                               `json:"source"`
	Inputs        []ContractQueryInputParameterMapping `json:"inputs,omitempty"`
	ResultColumns []query.ResultColumnMapping          `json:"resultColumns,omitempty"`
	// AssetRevision is a declaration about the revision of the SQL source that
	// this realization carries. It is optional; an empty value means the
	// Workspace does not declare one, not that the source is current.
	AssetRevision string `json:"assetRevision,omitempty"`
	// ContractRevision is the Contract Query signature digest the source was
	// authored against. An empty value means "not declared": drift cannot be
	// decided from it, and the plan reports the state as unbound.
	ContractRevision string `json:"contractRevision,omitempty"`
}

// Identityは、第一段階のSQL realizationをtarget + providerで識別する。
// 同じproviderに複数variantが必要になるまではvariant IDを先回りで導入しない。
func (r ContractQuerySQLRealization) Identity() string {
	return r.Target.Identity() + "/sql/" + string(r.Provider)
}

// Formはこのrealizationの実行形を返す。native SQL realizationに実行形の宣言は無く、
// この型が表す形は常にnative SQLである。
func (r ContractQuerySQLRealization) Form() DBExecutionForm {
	return DBExecutionFormNativeSQL
}

// ValidateContractは、SQL realizationとDatabase Contract Query signatureの対応が
// 明示情報だけで一意に決まることを検査する。SQL本文を解析してparameterやresult列を推測しない。
func (r ContractQuerySQLRealization) ValidateContract(contract database.QueryContract) error {
	if !r.Target.Valid() {
		return fmt.Errorf("%sのtarget identityが不完全です", sqlRealizationKind)
	}
	if !r.Provider.Known() {
		return fmt.Errorf("%s %sのDatabase provider %qは未定義です", sqlRealizationKind, r.Target.Identity(), r.Provider)
	}
	if r.Source == "" {
		return fmt.Errorf("%s %sにnative SQL sourceがありません", sqlRealizationKind, r.Identity())
	}
	if string(r.Target.Query) != contract.Name {
		return fmt.Errorf("%s %sのQuery %sとsignature %sが一致しません", sqlRealizationKind, r.Identity(), r.Target.Query, contract.Name)
	}
	if err := validateContractQueryInputMappings(sqlRealizationKind, r.Identity(), r.Inputs, contract); err != nil {
		return err
	}
	return validateContractQueryResultColumns(sqlRealizationKind, r.Identity(), r.ResultColumns)
}

// MapRuntimeParametersは、Contract Query input名で受け取った一回限りのruntime値を、
// SQL realizationで明示した物理parameter名へ対応付ける。値自体は変換せず、そのまま渡す。
//
// mappingされていないruntime inputや不足inputを黙って無視せず、SQL parameter名との一致からも補完しない。
func (r ContractQuerySQLRealization) MapRuntimeParameters(parameters map[string]any) (map[string]any, error) {
	return mapContractQueryRuntimeParameters(sqlRealizationKind, r.Identity(), r.Inputs, parameters)
}
