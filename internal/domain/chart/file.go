package chart

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Формат файла плана счетов (ExportChart / ImportChart).
const (
	FileFormat  = "ledger-it-chart"
	FileVersion = 1
)

// File — модель обмена: план счетов деревом без идентификаторов и остатков.
// Справочные объекты (commodity, склад, контрагент) заданы кодами. Теги json задают формат файла.
type File struct {
	Format   string        `json:"format"`
	Version  int           `json:"version"`
	Language string        `json:"language"` // информационное поле: язык данных БД-источника
	Accounts []FileAccount `json:"accounts"`
}

// FileAccount — счёт в файле. Children обязателен (у листа — пустой массив).
type FileAccount struct {
	Code          string        `json:"code"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	Role          string        `json:"role"`
	IsGroup       bool          `json:"is_group"`
	CommodityCode string        `json:"commodity_code,omitempty"`
	WarehouseCode string        `json:"warehouse_code,omitempty"`
	CounterCode   string        `json:"counterparty_code,omitempty"`
	PurposeKind   string        `json:"purpose_kind,omitempty"`
	PurposeCode   string        `json:"purpose_code,omitempty"`
	IsAuto        bool          `json:"is_auto"`
	AutoCode      string        `json:"auto_code,omitempty"`
	AutoName      string        `json:"auto_name,omitempty"`
	OpenedOn      int32         `json:"opened_on,omitempty"`
	Note          string        `json:"note,omitempty"`
	SystemCode    string        `json:"system_code,omitempty"`
	Children      []FileAccount `json:"children"`
}

// FileNode — узел файла в порядке обхода «родитель раньше детей».
type FileNode struct {
	Path    string // путь в файле: accounts[2].children[0]
	Parent  int    // индекс родителя в списке узлов, -1 для корня
	Account *FileAccount
}

// Nodes возвращает все счета файла в порядке обхода в глубину (родитель раньше детей).
func (f *File) Nodes() []FileNode {
	var res []FileNode
	var walk func(list []FileAccount, parent int, prefix string)
	walk = func(list []FileAccount, parent int, prefix string) {
		for i := range list {
			path := fmt.Sprintf("%s[%d]", prefix, i)
			res = append(res, FileNode{Path: path, Parent: parent, Account: &list[i]})
			walk(list[i].Children, len(res)-1, path+".children")
		}
	}
	walk(f.Accounts, -1, "accounts")
	return res
}

// Validate проверяет файл целиком без обращения к БД: формат, обязательные поля, перечисления, форму группа/лист,
// коды, уникальность кодов среди братьев, совпадение типа с родителем, назначение и привязки системных кодов
// (каждый код из known — ровно один раз). Первая найденная проблема → VALIDATION с details.field = путь в файле.
func (f *File) Validate(sep shared.Separator, known []shared.SystemAccountCode) error {
	switch {
	case f.Format != FileFormat:
		return shared.Validation("format", fmt.Sprintf("format must be %q", FileFormat)).Reason("FILE_FORMAT_INVALID").With("want", FileFormat)
	case f.Version != FileVersion:
		return shared.Validation("version", fmt.Sprintf("unsupported version %d, want %d", f.Version, FileVersion)).Reason("FILE_VERSION_UNSUPPORTED").With("version", f.Version).With("want", FileVersion)
	case len(f.Accounts) == 0:
		return shared.Validation("accounts", "accounts is required and must not be empty").Reason("REQUIRED")
	}
	enums := shared.EnumValues()
	nodes := f.Nodes()
	seen := fileSeen{sibs: map[sibKey]bool{}, bound: map[string]string{}, purposes: map[string]bool{}}
	for _, n := range nodes {
		a, at := n.Account, func(field string) string { return n.Path + "." + field }
		if err := validateNode(a, at, sep, enums); err != nil {
			return err
		}
		if n.Parent >= 0 && nodes[n.Parent].Account.Type != a.Type {
			return shared.Validation(at("type"), "type must be the same as the parent's type").Reason("CHILD_TYPE_MISMATCH")
		}
		if err := seen.check(n, at, known); err != nil {
			return err
		}
	}
	var missing []string
	for _, c := range known {
		if _, ok := seen.bound[string(c)]; !ok {
			missing = append(missing, string(c))
		}
	}
	if len(missing) > 0 {
		return shared.Validation("accounts", "system codes are not bound: "+strings.Join(missing, ", ")).With("missing_system_codes", missing).Reason("SYSTEM_CODES_UNBOUND").With("codes", strings.Join(missing, ", "))
	}
	return nil
}

// sibKey — ключ уникальности кода среди братьев.
type sibKey struct {
	parent int
	code   string
}

// fileSeen — уже встреченные коды, назначения и привязки системных кодов при обходе файла.
type fileSeen struct {
	sibs     map[sibKey]bool
	bound    map[string]string // системный код → путь привязанного узла
	purposes map[string]bool
}

// check проверяет уникальность кода среди братьев, назначения и системного кода узла и запоминает их.
func (s *fileSeen) check(n FileNode, at func(string) string, known []shared.SystemAccountCode) error {
	a := n.Account
	sk := sibKey{n.Parent, a.Code}
	if s.sibs[sk] {
		return shared.Validation(at("code"), fmt.Sprintf("duplicate code %q among siblings", a.Code)).Reason("CODE_DUPLICATE_IN_PARENT").With("code", a.Code)
	}
	s.sibs[sk] = true
	if a.PurposeKind != "" {
		pk := a.PurposeKind + "/" + a.PurposeCode
		if s.purposes[pk] {
			return shared.Validation(at("purpose_code"), "the purpose is already assigned to another account").Reason("PURPOSE_ALREADY_ASSIGNED")
		}
		s.purposes[pk] = true
	}
	if a.SystemCode == "" {
		return nil
	}
	if !slices.Contains(known, shared.SystemAccountCode(a.SystemCode)) {
		return shared.Validation(at("system_code"), fmt.Sprintf("unknown system code %q", a.SystemCode)).Reason("SYSTEM_CODE_UNKNOWN").With("code", a.SystemCode)
	}
	if prev, dup := s.bound[a.SystemCode]; dup {
		return shared.Validation(at("system_code"), fmt.Sprintf("system code %q is already bound at %s", a.SystemCode, prev)).Reason("SYSTEM_CODE_DUPLICATE").With("code", a.SystemCode)
	}
	s.bound[a.SystemCode] = n.Path
	return nil
}

// validateNode — проверки одного узла, не зависящие от остальных.
func validateNode(a *FileAccount, at func(string) string, sep shared.Separator, enums map[shared.LookupTable][]string) error {
	if a.Code == "" {
		return shared.Validation(at("code"), "code is required").Reason("REQUIRED")
	}
	if err := shared.Code(a.Code).ValidateFor(sep); err != nil {
		e := shared.Validation(at("code"), err.Error())
		var se *shared.Error
		if errors.As(err, &se) {
			for k, v := range se.Details {
				if k != "field" {
					e = e.With(k, v)
				}
			}
		}
		return e
	}
	if strings.TrimSpace(a.Name) == "" {
		return shared.Validation(at("name"), "name is required").Reason("REQUIRED")
	}
	if a.Type == "" {
		return shared.Validation(at("type"), "type is required").Reason("REQUIRED")
	}
	if !slices.Contains(enums[shared.TableAccountTypes], a.Type) {
		return shared.Validation(at("type"), fmt.Sprintf("unknown account type %q", a.Type)).Reason("UNKNOWN_VALUE").With("value", a.Type)
	}
	if a.Role == "" {
		return shared.Validation(at("role"), "role is required").Reason("REQUIRED")
	}
	if !slices.Contains(enums[shared.TableAccountRoles], a.Role) {
		return shared.Validation(at("role"), fmt.Sprintf("unknown account role %q", a.Role)).Reason("UNKNOWN_VALUE").With("value", a.Role)
	}
	if a.IsGroup != (a.Role == string(shared.RoleGroup)) {
		return shared.Validation(at("role"), "role 'group' is for groups (is_group=true) only, and groups must have it").Reason("ROLE_GROUP_MISMATCH")
	}
	return validateNodeShape(a, at, enums)
}

// validateNodeShape — проверки формы узла: дети, привязки группы/листа, назначение, автосчёт, дата открытия.
func validateNodeShape(a *FileAccount, at func(string) string, enums map[shared.LookupTable][]string) error {
	if a.Children == nil {
		return shared.Validation(at("children"), "children is required (use [] for a leaf)").Reason("CHILDREN_REQUIRED")
	}
	if a.IsGroup {
		if a.CommodityCode != "" || a.WarehouseCode != "" || a.CounterCode != "" {
			return shared.Validation(at("commodity_code"), "a group must not have commodity, warehouse or counterparty").Reason("GROUP_HAS_LEAF_FIELDS")
		}
	} else {
		if len(a.Children) > 0 {
			return shared.Validation(at("children"), "a leaf account must not have children").Reason("LEAF_HAS_CHILDREN")
		}
		if a.CommodityCode == "" {
			return shared.Validation(at("commodity_code"), "commodity_code is required for a non-group account").Reason("REQUIRED")
		}
	}
	if err := validateFilePurpose(a, at, enums); err != nil {
		return err
	}
	if !a.IsAuto && (a.AutoCode != "" || a.AutoName != "") {
		return shared.Validation(at("auto_code"), "auto_code and auto_name are for auto accounts (is_auto=true) only").Reason("AUTO_FIELDS_NOT_AUTO")
	}
	if a.OpenedOn != 0 {
		if _, err := shared.ParseDate(a.OpenedOn); err != nil {
			return shared.Validation(at("opened_on"), "invalid date, want YYYYMMDD").Reason("INVALID_DATE")
		}
	}
	return nil
}

func validateFilePurpose(a *FileAccount, at func(string) string, enums map[shared.LookupTable][]string) error {
	switch {
	case a.PurposeKind == "" && a.PurposeCode == "":
		return nil
	case a.PurposeKind == "":
		return shared.Validation(at("purpose_kind"), "purpose_kind and purpose_code must be set together").Reason("PURPOSE_PAIR_REQUIRED")
	case a.PurposeCode == "":
		return shared.Validation(at("purpose_code"), "purpose_kind and purpose_code must be set together").Reason("PURPOSE_PAIR_REQUIRED")
	case !slices.Contains(enums[shared.TableAccountPurposeKinds], a.PurposeKind):
		return shared.Validation(at("purpose_kind"), fmt.Sprintf("unknown purpose kind %q", a.PurposeKind)).Reason("UNKNOWN_VALUE").With("value", a.PurposeKind)
	case !a.IsGroup:
		return shared.Validation(at("purpose_kind"), "purpose can be assigned to groups only").Reason("PURPOSE_GROUPS_ONLY")
	}
	return nil
}
