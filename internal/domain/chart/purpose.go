package chart

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Purpose — вид назначения счетов с шаблонами автосоздания (строка account_purpose_kinds).
type Purpose struct {
	kind       shared.PurposeKind
	name       shared.Name
	refTable   shared.RefTable
	parentCode shared.SystemAccountCode
	itemRole   shared.AccountRole
	itemType   shared.AccountType
	groupCode  *CodeTemplate // nil = группа объекта не создаётся
	groupName  *CodeTemplate
	itemCode   CodeTemplate
	itemName   CodeTemplate
}

// PurposeSnapshot — состояние вида назначения как значения (для репозитория и DTO).
type PurposeSnapshot struct {
	Kind                 shared.PurposeKind
	Name                 shared.Name
	RefTable             shared.RefTable
	ParentSystemCode     shared.SystemAccountCode
	ItemRole             shared.AccountRole
	ItemType             shared.AccountType
	GroupCode, GroupName *shared.TemplateText
	ItemCode, ItemName   shared.TemplateText
}

// RestorePurpose разбирает сохранённые шаблоны.
func RestorePurpose(s PurposeSnapshot) (*Purpose, error) {
	p := &Purpose{kind: s.Kind, name: s.Name, refTable: s.RefTable, parentCode: s.ParentSystemCode, itemRole: s.ItemRole, itemType: s.ItemType}
	var err error
	if (s.GroupCode == nil) != (s.GroupName == nil) {
		return nil, shared.Validation("group_code_template", "group templates must be set together").Reason("GROUP_TEMPLATES_TOGETHER")
	}
	if s.GroupCode != nil {
		p.groupCode, p.groupName = new(CodeTemplate), new(CodeTemplate)
		if *p.groupCode, err = ParseTemplate(*s.GroupCode); err != nil {
			return nil, err
		}
		if *p.groupName, err = ParseTemplate(*s.GroupName); err != nil {
			return nil, err
		}
	}
	if p.itemCode, err = ParseTemplate(s.ItemCode); err != nil {
		return nil, err
	}
	if p.itemName, err = ParseTemplate(s.ItemName); err != nil {
		return nil, err
	}
	return p, nil
}

// Snapshot возвращает состояние вида назначения.
func (p *Purpose) Snapshot() PurposeSnapshot {
	s := PurposeSnapshot{Kind: p.kind, Name: p.name, RefTable: p.refTable, ParentSystemCode: p.parentCode,
		ItemRole: p.itemRole, ItemType: p.itemType, ItemCode: p.itemCode.raw, ItemName: p.itemName.raw}
	if p.groupCode != nil {
		gc, gn := p.groupCode.raw, p.groupName.raw
		s.GroupCode, s.GroupName = &gc, &gn
	}
	return s
}

// Kind возвращает код вида назначения.
func (p *Purpose) Kind() shared.PurposeKind { return p.kind }

// HasGroup — задан ли шаблон группы объекта.
func (p *Purpose) HasGroup() bool { return p.groupCode != nil }

// TemplatesPatch — изменение шаблонов: nil = не менять; ClearGroup обнуляет шаблоны группы.
type TemplatesPatch struct {
	GroupCode, GroupName *shared.TemplateText
	ItemCode, ItemName   *shared.TemplateText
	ClearGroup           bool
}

// SetTemplates применяет изменение шаблонов с проверкой подстановок, '|' и разделителя sep.
func (p *Purpose) SetTemplates(patch TemplatesPatch, sep shared.Separator) error {
	next := *p
	if patch.ClearGroup {
		if patch.GroupCode != nil || patch.GroupName != nil {
			return shared.Validation("clear_group_templates", "clear_group_templates conflicts with group templates").Reason("CLEAR_TEMPLATES_CONFLICT")
		}
		next.groupCode, next.groupName = nil, nil
	}
	if err := next.setGroupTemplates(patch, sep); err != nil {
		return err
	}
	if (next.groupCode == nil) != (next.groupName == nil) {
		return shared.Validation("group_name_template", "group code and name templates must be set together").Reason("GROUP_TEMPLATES_TOGETHER")
	}
	if err := next.setItemTemplates(patch, sep); err != nil {
		return err
	}
	*p = next
	return nil
}

// parseTemplate разбирает и проверяет шаблон поля field; ошибка получает details.field.
func parseTemplate(field string, src *shared.TemplateText, scope TemplateScope, sep shared.Separator) (*CodeTemplate, error) {
	t, err := ParseTemplate(*src)
	if err == nil {
		err = t.Validate(scope, sep)
	}
	if e, ok := shared.AsError(err); ok {
		return nil, e.With("field", field)
	}
	return &t, err
}

// setGroupTemplates применяет шаблоны группы из patch.
func (p *Purpose) setGroupTemplates(patch TemplatesPatch, sep shared.Separator) error {
	for _, f := range []struct {
		field string
		src   *shared.TemplateText
		dst   **CodeTemplate
	}{
		{"group_code_template", patch.GroupCode, &p.groupCode},
		{"group_name_template", patch.GroupName, &p.groupName},
	} {
		if f.src == nil {
			continue
		}
		t, err := parseTemplate(f.field, f.src, ScopeGroup, sep)
		if err != nil {
			return err
		}
		*f.dst = t
	}
	return nil
}

// setItemTemplates применяет шаблоны объекта (листа) из patch; пустой шаблон недопустим.
func (p *Purpose) setItemTemplates(patch TemplatesPatch, sep shared.Separator) error {
	for _, f := range []struct {
		field string
		src   *shared.TemplateText
		dst   *CodeTemplate
	}{
		{"item_code_template", patch.ItemCode, &p.itemCode},
		{"item_name_template", patch.ItemName, &p.itemName},
	} {
		if f.src == nil {
			continue
		}
		if *f.src == "" {
			return shared.Validation(f.field, "template must not be empty").Reason("TEMPLATE_EMPTY")
		}
		t, err := parseTemplate(f.field, f.src, ScopeItem, sep)
		if err != nil {
			return err
		}
		*f.dst = *t
	}
	return nil
}

// CheckSeparator проверяет, что sep не встречается в литералах шаблонов (иначе INVALID_SEPARATOR).
func (p *Purpose) CheckSeparator(sep shared.Separator) error {
	for _, t := range []*CodeTemplate{p.groupCode, p.groupName, &p.itemCode, &p.itemName} {
		if t != nil && t.HasSeparator(sep) {
			return shared.InvalidSeparator("separator %q is used in a code template of %q", string(sep), string(p.kind)).Reason("SEPARATOR_IN_TEMPLATE").With("separator", string(sep))
		}
	}
	return nil
}

// Preview — результат шаблонов без создания счетов.
type Preview struct {
	GroupCode, ItemCode shared.Code
	GroupName, ItemName shared.Name
}

func (p *Purpose) render(group, item TemplateData, sep shared.Separator) (Preview, error) {
	var res Preview
	var err error
	if p.groupCode != nil {
		if res.GroupCode, err = NormalizeCode(p.groupCode.Render(group), sep); err != nil {
			return res, err
		}
		res.GroupName = NormalizeName(p.groupName.Render(group))
	}
	if res.ItemCode, err = NormalizeCode(p.itemCode.Render(item), sep); err != nil {
		return res, err
	}
	res.ItemName = NormalizeName(p.itemName.Render(item))
	return res, nil
}

// PreviewFor рендерит шаблоны для объекта и commodity (Settings.PreviewAccountCode).
func PreviewFor(ctx context.Context, d Deps, kind shared.PurposeKind, id shared.PurposeID, c shared.CommodityID,
	sep shared.Separator) (Preview, error) {
	p, err := d.Purposes.Get(ctx, kind)
	if err != nil {
		return Preview{}, err
	}
	obj, err := d.Subjects.Subject(ctx, p.refTable, id)
	if err != nil {
		return Preview{}, subjectErr(err, "purpose_id")
	}
	cm, err := d.Subjects.Subject(ctx, shared.RefCommodities, shared.PurposeID(c))
	if err != nil {
		return Preview{}, subjectErr(err, "commodity_id")
	}
	return p.render(dataOf(obj, nil), dataOf(obj, &cm), sep)
}

func dataOf(obj Subject, cm *Subject) TemplateData {
	d := TemplateData{ID: obj.ID, Code: obj.Code, Name: obj.Name}
	if cm != nil {
		d.CommodityID, d.CommodityCode, d.CommodityName = shared.CommodityID(cm.ID), cm.Code, cm.Name
	}
	return d
}

func subjectErr(err error, field string) error {
	if shared.IsNotFound(err) {
		return shared.Validation(field, "object not found").Reason("OBJECT_NOT_FOUND")
	}
	return err
}

// ValidatePurpose проверяет назначение счёта: вид существует, тип группы = item_type вида, объект существует,
// пара (вид, id) не занята другой группой (CONFLICT).
func ValidatePurpose(ctx context.Context, d Deps, a *Account) error {
	if a.purposeKind == "" {
		return nil
	}
	p, err := d.Purposes.Get(ctx, a.purposeKind)
	if err != nil {
		if shared.IsNotFound(err) {
			return shared.Validation("purpose_kind", "unknown purpose kind").Reason("UNKNOWN_PURPOSE_KIND")
		}
		return err
	}
	if p.itemType != a.typ {
		return shared.Validation("type", "group type must be "+string(p.itemType)+" for purpose "+string(p.kind)).Reason("GROUP_TYPE_MISMATCH").With("type", string(p.itemType))
	}
	if _, err = d.Subjects.Subject(ctx, p.refTable, a.purposeID); err != nil {
		return subjectErr(err, "purpose_id")
	}
	other, err := d.Accounts.FindByPurpose(ctx, a.purposeKind, a.purposeID)
	switch {
	case shared.IsNotFound(err):
		return nil
	case err != nil:
		return err
	case other.id != a.id:
		return shared.Conflict("purpose (%s, %d) is already assigned to %s", p.kind, a.purposeID, other.fullCode).Reason("PURPOSE_ALREADY_ASSIGNED").With("account", other.fullCode)
	}
	return nil
}
