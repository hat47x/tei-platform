package workspace

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// loadContractQueryRealizationsは、loadDatabases後に実行されるDatabase補助authoringの読み込み段階で、
// Relation Storageを既存Persistence Mappingへ合流したうえでContract Query実現定義を読み込む。
//
// Relation Storageの処理自体は専用loaderへ分離する。ここから委譲するのは、巨大なloader.goへ
// 新しいdispatchを埋め込まず、Database本体を読み終えた後という既存の順序を保つためである。
// Databaseディレクトリ名やfile名は整理上の配置であり、target identityの補完には使わない。
// 外部native SQL fileはauthoring sourceと分離し、implementation contributionとして追跡する。
//
// 同じディレクトリに、native SQL、ストアドプロシージャ、DB関数のrealizationを並べて置ける。
// block keywordが実行形を決め、file名や配置から実行形を推測しない。
func loadContractQueryRealizations(root string, r *Result) error {
	if err := loadRelationStorageAuthorings(root, r); err != nil {
		return err
	}

	files, err := listPinnedUnitFiles(root, r, filepath.Join(root, "databases"), []string{"query-realizations"}, "*.tei")
	if err != nil {
		return err
	}
	for _, path := range files {
		src, err := readSourceForLoad(root, r, path)
		if err != nil {
			return err
		}
		authoring, err := syntax.NewParser(string(src)).ParseContractQueryRealizationAuthoring()
		if err != nil {
			if err := r.collectSourceError(path, err); err != nil {
				return err
			}
			continue
		}
		switch {
		case authoring.SQL != nil:
			if err := appendSQLRealization(root, r, path, authoring.SQL); err != nil {
				return err
			}
		case authoring.Callable != nil:
			if err := appendCallableRealization(root, r, path, authoring.Callable); err != nil {
				return err
			}
		}
	}
	inheritOptionalQueryInputs(&r.World)
	sort.Slice(r.World.ContractQuerySQLRealizations, func(i, j int) bool {
		return r.World.ContractQuerySQLRealizations[i].Identity() < r.World.ContractQuerySQLRealizations[j].Identity()
	})
	sort.Slice(r.World.ContractQueryCallableRealizations, func(i, j int) bool {
		return r.World.ContractQueryCallableRealizations[i].Identity() < r.World.ContractQueryCallableRealizations[j].Identity()
	})
	return nil
}

// appendSQLRealization stores one native SQL realization. An external SQL file
// is recorded as the implementation contribution of the authoring source that
// names it; the authoring document stays the authoring contribution.
func appendSQLRealization(root string, r *Result, path string, authoring *syntax.ContractQuerySQLRealizationAuthoring) error {
	realizationDef := authoring.Value
	if authoring.NativeSQLPath != "" {
		nativePath, err := resolveNativeSQLFile(root, path, authoring.NativeSQLPath)
		if err != nil {
			return fmt.Errorf("%s: SQL file %q: %w", path, authoring.NativeSQLPath, err)
		}
		nativeSource, err := readSourceForLoad(root, r, nativePath)
		if err != nil {
			return fmt.Errorf("%s: read SQL file %q: %w", path, authoring.NativeSQLPath, err)
		}
		realizationDef.Source = strings.TrimSpace(string(nativeSource))
		r.SourceContributions = append(r.SourceContributions, SourceContribution{
			Subject: sourceindex.Subject{Kind: "contract-query-sql-realization", ID: realizationDef.Identity()},
			File:    relPath(root, nativePath),
			Role:    sourceindex.RoleImplementation,
		})
	}
	identity := realizationDef.Identity()
	sourceKey := "contract-query-sql-realization:" + identity
	if previous, exists := r.Sources[sourceKey]; exists {
		return fmt.Errorf("%s: Contract Query SQL realization %s is already defined in %s", path, identity, previous.File)
	}
	r.World.ContractQuerySQLRealizations = append(r.World.ContractQuerySQLRealizations, realizationDef)
	r.Sources[sourceKey] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	r.SourceContributions = append(r.SourceContributions, SourceContribution{
		Subject: sourceindex.Subject{Kind: "contract-query-sql-realization", ID: identity},
		File:    relPath(root, path),
		Role:    sourceindex.RoleAuthoring,
	})
	return nil
}

// appendCallableRealization stores one stored procedure or database function
// realization. The database object itself is outside the Workspace, so only
// the authoring document contributes source here; the plan reports the object
// and its declared asset revision separately.
func appendCallableRealization(root string, r *Result, path string, authoring *syntax.ContractQueryCallableRealizationAuthoring) error {
	realizationDef := authoring.Value
	identity := realizationDef.Identity()
	sourceKey := "contract-query-callable-realization:" + identity
	if previous, exists := r.Sources[sourceKey]; exists {
		return fmt.Errorf("%s: Contract Query callable realization %s is already defined in %s", path, identity, previous.File)
	}
	r.World.ContractQueryCallableRealizations = append(r.World.ContractQueryCallableRealizations, realizationDef)
	r.Sources[sourceKey] = SourceLocation{File: relPath(root, path), Line: 1, Column: 1}
	r.SourceContributions = append(r.SourceContributions, SourceContribution{
		Subject: sourceindex.Subject{Kind: "contract-query-callable-realization", ID: identity},
		File:    relPath(root, path),
		Role:    sourceindex.RoleAuthoring,
	})
	return nil
}

// inheritOptionalQueryInputs copies "may be left out" from the Contract Query
// signature onto each realization's input mapping. The signature states it
// once; a mapping has no syntax to repeat it.
func inheritOptionalQueryInputs(w *ir.World) {
	optional := map[string]bool{}
	for _, db := range w.Databases {
		for _, contract := range db.Contracts {
			for _, query := range contract.Queries {
				for _, input := range query.Inputs {
					if input.Nullable {
						optional[string(db.ID)+"/"+string(contract.ID)+"/"+query.Name+"/"+string(input.Name)] = true
					}
				}
			}
		}
	}
	mark := func(target realization.ContractQueryTarget, inputs []realization.ContractQueryInputParameterMapping) {
		for i := range inputs {
			key := string(target.Database) + "/" + string(target.Contract) + "/" + string(target.Query) + "/" + string(inputs[i].Input)
			inputs[i].Nullable = inputs[i].Nullable || optional[key]
		}
	}
	for i := range w.ContractQuerySQLRealizations {
		mark(w.ContractQuerySQLRealizations[i].Target, w.ContractQuerySQLRealizations[i].Inputs)
	}
	for i := range w.ContractQueryCallableRealizations {
		mark(w.ContractQueryCallableRealizations[i].Target, w.ContractQueryCallableRealizations[i].Inputs)
	}
}
