// Package orgperson は、decidedbinding ã®PersonLink が返した person_id が、実際の組織モデルの
// Data に存在するかを確かめる境界である。
//
// なぜ必要か：decidedbinding ã®PersonLink は person_id を不透明な文字列として保存し、組織Dataを
// 解釈しない（意図的な境界。#2386のOwnerが組織モデルを所有する）。しかし
// 「存在しない人物へ結び付いている」ことに誰も気づかないまま進むと、所属や権限の
// 判断が空の人物に対して行われる。この層は**存在確認だけ**を行い、所属・役職・権限は
// 一切導出しない。
//
// この層が決めないこと：
//
//   - 所属（Membership）・役職・権限。person_id が実在することは、その人物が
//     何をしてよいかを決めない。
//   - 人物の同一性（同じ人物か）。それは decidedbinding ã®PersonLink の決定である。
//   - 組織モデルの解釈の正本。この層は既存の Semantic World を読み、
//     Person Data の識別子を集合として扱うだけである。
//
// 設計の全体は plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md を参照。
package orgperson

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// PersonDataID は、組織モデルの Person Data の正準IDである。
// 組織モデルがこのIDで Person を持つことを、この層は前提にする。
const PersonDataID core.CanonicalID = "organization.person"

// PersonIDAttributeID は、Person の識別子属性の正準IDである。
const PersonIDAttributeID core.CanonicalID = "organization.person.person_id"

// Directory は、組織モデルから見える Person 識別子の集合を返す境界である。
//
// 実装は既存の Semantic World を読む（WorldDirectory）か、配備の組織Providerへ
// 問い合わせる。この層は集合を受け取り、存在確認だけを行う。
type Directory interface {
	PersonIDs(context.Context) (map[string]bool, error)
}

// Outcome は存在確認の結果である。
type Outcome string

const (
	// OutcomePresent は、person_id が組織モデルに存在することを表す。
	OutcomePresent Outcome = "present"
	// OutcomeAbsent は、存在しなかったことを表す。実行障害ではない。
	OutcomeAbsent Outcome = "absent"
)

// CheckResult は存在確認の結果である。
type CheckResult struct {
	Outcome Outcome
	// PersonID は確認した識別子をそのまま返す。正規化しない。
	PersonID string
}

// Check は、person_id が組織モデルに存在するかを確かめる。
//
// 返すerrorは実行エラーだけである（Directoryの障害、入力の不完全）。
// 存在しないことは OutcomeAbsent として返し、error にしない。
//
// **存在することは許可ではない。** この層は所属・役職・権限を返さない。
func Check(ctx context.Context, directory Directory, personID string) (CheckResult, error) {
	if ctx == nil {
		return CheckResult{}, errors.New("no context is specified to check an organization person")
	}
	if directory == nil {
		return CheckResult{}, errors.New("no organization directory is specified")
	}
	if strings.TrimSpace(personID) == "" {
		return CheckResult{}, errors.New("the organization person identity to check is empty")
	}
	if strings.ContainsAny(personID, "\x00\r\n") {
		return CheckResult{}, errors.New("the organization person identity contains a control character")
	}

	ids, err := directory.PersonIDs(ctx)
	if err != nil {
		return CheckResult{}, fmt.Errorf("organization person directory could not be read: %w", err)
	}
	if ids[personID] {
		return CheckResult{Outcome: OutcomePresent, PersonID: personID}, nil
	}
	return CheckResult{Outcome: OutcomeAbsent, PersonID: personID}, nil
}

// CheckAll は、複数の person_id を一度のDirectory読みで確かめる。
//
// 戻り値の missing は、与えられた順序を保つ。存在するものは含めない。
// 一つの読みで済ませるのは、途中で組織Dataが変わって「一部だけ存在する」という
// 一貫性のない答えを作らないためである（読みの間の変化は防げないが、
// 少なくとも一つの答えは一つの読みから作る）。
func CheckAll(ctx context.Context, directory Directory, personIDs []string) (missing []string, err error) {
	if ctx == nil {
		return nil, errors.New("no context is specified to check organization persons")
	}
	if directory == nil {
		return nil, errors.New("no organization directory is specified")
	}
	ids, err := directory.PersonIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("organization person directory could not be read: %w", err)
	}
	for _, personID := range personIDs {
		if err := validatePersonID(personID); err != nil {
			return nil, err
		}
		if !ids[personID] {
			missing = append(missing, personID)
		}
	}
	return missing, nil
}

func validatePersonID(personID string) error {
	if strings.TrimSpace(personID) == "" {
		return errors.New("an organization person identity to check is empty")
	}
	if strings.ContainsAny(personID, "\x00\r\n") {
		return errors.New("an organization person identity contains a control character")
	}
	return nil
}

// World は、既存の Semantic World から Person 識別子を集める。
// 組織Dataの解釈をこの層で作り直さず、既存の読み込み結果をそのまま使う。
type World struct {
	// Namespaces は、読み込んだ Workspace の意味空間である。
	Namespaces []semantic.Namespace
	// PersonValues は、Person Data の識別子属性に現れる値の集合である。
	//
	// Semantic World の宣言（Data/Attribute）は**型**を述べるもので、個々の
	// 人物の値ではない。実在する人物の集合は、組織モデルのOwnerが読む
	// 実Data（DBまたは実Source）から来る。このフィールドはその供給口である。
	// nil のままなら「誰も実在しない」ではなく、
	// 「値を供給する経路が無い」として構築時に拒否する。
	PersonValues map[string]bool
}

// PersonIDs は Directory を実装する。
//
// Data 自体が存在しない場合は、構築不備として実行エラーを返す。
// 「Person Data が無いから全員不在」と答えると、設定漏れが
// 「この人物は組織に居ない」という業務判断に化ける。
func (w World) PersonIDs(_ context.Context) (map[string]bool, error) {
	if w.PersonValues == nil {
		return nil, errors.New("organization person values are not supplied to the world directory")
	}
	personData, ok := findData(w.Namespaces, PersonDataID)
	if !ok {
		return nil, fmt.Errorf("the organization model declares no %s Data", PersonDataID)
	}
	if !hasAttribute(personData, PersonIDAttributeID) {
		return nil, fmt.Errorf("%s declares no %s attribute", PersonDataID, PersonIDAttributeID)
	}
	out := make(map[string]bool, len(w.PersonValues))
	for id := range w.PersonValues {
		out[id] = true
	}
	return out, nil
}

// SortedPersonIDs は、Directory から読んだ識別子を並べ替えて返す。
// 診断・監査の表示を決定論的にするためであり、存在確認には使わない。
func SortedPersonIDs(ctx context.Context, directory Directory) ([]string, error) {
	if directory == nil {
		return nil, errors.New("no organization directory is specified")
	}
	ids, err := directory.PersonIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("organization person directory could not be read: %w", err)
	}
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

func findData(namespaces []semantic.Namespace, id core.CanonicalID) (semantic.Data, bool) {
	for _, namespace := range namespaces {
		for _, data := range namespace.Data {
			if data.ID == id {
				return data, true
			}
		}
	}
	return semantic.Data{}, false
}

func hasAttribute(data semantic.Data, id core.CanonicalID) bool {
	for _, attribute := range data.Attributes {
		if attribute.ID == id {
			return true
		}
	}
	return false
}
