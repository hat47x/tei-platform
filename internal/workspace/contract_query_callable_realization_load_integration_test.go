package workspace_test

import (
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestWorkspaceLoadIncludesContractQueryCallableRealization(t *testing.T) {
	root := t.TempDir()
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	const realizationPath = "databases/master-data/query-realizations/find-by-id-procedure.tei"
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, filepath.FromSlash(realizationPath)), `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result {
        column CUSTOMER_ID -> customer.customer.customer_id
    }
    asset-revision "sha256:object-one"
}
`)

	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("callable realizationを含むWorkspaceを読み込めません: %v", err)
	}
	if len(result.World.ContractQueryCallableRealizations) != 1 {
		t.Fatalf("callable realizationの読込み件数が期待値と異なります: %#v", result.World.ContractQueryCallableRealizations)
	}
	realizationDef := result.World.ContractQueryCallableRealizations[0]
	if realizationDef.Identity() != "master_data/master_data.customer/find_by_id/stored-procedure/oracle" {
		t.Fatalf("callable realization identityが変わっています: %s", realizationDef.Identity())
	}
	if realizationDef.Callable.Identity() != "customer_api.find_customer" {
		t.Fatalf("database object identityが変わっています: %s", realizationDef.Callable.Identity())
	}
	if realizationDef.AssetRevision != "sha256:object-one" {
		t.Fatalf("asset revisionの宣言が失われています: %#v", realizationDef)
	}
	if result.Sources["contract-query-callable-realization:"+realizationDef.Identity()].File != realizationPath {
		t.Fatalf("callable realizationのauthoring sourceを追跡できません: %#v", result.Sources)
	}

	index, err := workspace.BuildSourceIndex(root, result)
	if err != nil {
		t.Fatalf("callable realizationを含むSource Indexを構築できません: %v", err)
	}
	refs := index.ReferencesFor(sourceindex.Subject{Kind: "contract-query-callable-realization", ID: realizationDef.Identity()})
	var authoringRef *sourceindex.Reference
	for i := range refs {
		if refs[i].Role == sourceindex.RoleAuthoring {
			authoringRef = &refs[i]
			break
		}
	}
	if authoringRef == nil || authoringRef.ArtifactPath != realizationPath {
		t.Fatalf("callable realizationのauthoring provenanceがSource Indexにありません: %#v", refs)
	}
}

func TestWorkspaceLoadKeepsBothRealizationFormsInOneDirectory(t *testing.T) {
	root := t.TempDir()
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "sql.tei"), `contract-query-sql-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    sql oracle { select CUSTOMER_ID from CUSTOMER_MASTER }
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}
`)
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "procedure.tei"), `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}
`)

	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("両方のrealization形式を含むWorkspaceを読み込めません: %v", err)
	}
	if len(result.World.ContractQuerySQLRealizations) != 1 || len(result.World.ContractQueryCallableRealizations) != 1 {
		t.Fatalf("実行形ごとの件数が期待値と異なります: sql=%d callable=%d",
			len(result.World.ContractQuerySQLRealizations), len(result.World.ContractQueryCallableRealizations))
	}
}

func TestWorkspaceLoadRejectsDuplicateCallableRealization(t *testing.T) {
	root := t.TempDir()
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), `database master_data {
    kind relational
    ownership external-observed
}
`)
	body := `contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure oracle "customer_api.find_customer"
    input id -> customer_id
    result { column CUSTOMER_ID -> customer.customer.customer_id }
}
`
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "a.tei"), body)
	mustWriteContractQuerySQLFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "b.tei"), body)

	if _, err := workspace.Load(root); err == nil {
		t.Fatalf("same callable realization declared twice was accepted")
	}
}
