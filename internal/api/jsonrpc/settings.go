package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Settings реализует ledgerv1.SettingsServiceServer.
type Settings struct {
	cmd *commands.Settings
	qry *queries.Settings
}

var _ ledgerv1.SettingsServiceServer = (*Settings)(nil)

// NewSettings создаёт адаптер SettingsService.
func NewSettings(cmd *commands.Settings, qry *queries.Settings) *Settings { return &Settings{cmd, qry} }

// List возвращает все настройки.
func (s *Settings) List(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.SettingsListResponse, error) {
	es, err := s.qry.List(ctx)
	return call(es, err, settingsList)
}

// Get возвращает настройку по ключу.
func (s *Settings) Get(ctx context.Context, req *ledgerv1.GetSettingRequest) (*ledgerv1.SettingItem, error) {
	e, err := s.qry.Get(ctx, shared.SettingKey(req.GetKey()))
	return call(e, err, settingItem)
}

// Set меняет настройку.
func (s *Settings) Set(ctx context.Context, req *ledgerv1.SetSettingRequest) (*ledgerv1.SettingItem, error) {
	e, err := s.cmd.Set(ctx, shared.SettingKey(req.GetKey()), shared.SettingValue(req.GetValue()))
	return call(e, err, settingItem)
}

func templateMsg(p *chart.Purpose) *ledgerv1.AccountTemplate {
	sn := p.Snapshot()
	m := &ledgerv1.AccountTemplate{PurposeKind: string(sn.Kind), Name: string(sn.Name), RefTable: string(sn.RefTable),
		ParentSystemCode: string(sn.ParentSystemCode), ItemRole: string(sn.ItemRole),
		ItemCodeTemplate: string(sn.ItemCode), ItemNameTemplate: string(sn.ItemName)}
	if sn.GroupCode != nil {
		m.GroupCodeTemplate, m.GroupNameTemplate = string(*sn.GroupCode), string(*sn.GroupName)
	}
	return m
}

// ListAccountTemplates возвращает виды назначения с шаблонами.
func (s *Settings) ListAccountTemplates(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.ListAccountTemplatesResponse, error) {
	ps, err := s.qry.ListAccountTemplates(ctx)
	return call(ps, err, func(ps []*chart.Purpose) *ledgerv1.ListAccountTemplatesResponse {
		return &ledgerv1.ListAccountTemplatesResponse{Items: mapSlice(ps, templateMsg)}
	})
}

func tpl(p *string) *shared.TemplateText {
	if p == nil {
		return nil
	}
	t := shared.TemplateText(*p)
	return &t
}

// SetAccountTemplates меняет шаблоны вида назначения.
func (s *Settings) SetAccountTemplates(ctx context.Context, req *ledgerv1.SetAccountTemplatesRequest) (*ledgerv1.AccountTemplate, error) {
	p, err := s.cmd.SetAccountTemplates(ctx, commands.SetTemplatesCmd{Kind: shared.PurposeKind(req.GetPurposeKind()),
		Patch: chart.TemplatesPatch{
			GroupCode: tpl(req.GroupCodeTemplate), GroupName: tpl(req.GroupNameTemplate),
			ItemCode: tpl(req.ItemCodeTemplate), ItemName: tpl(req.ItemNameTemplate), ClearGroup: req.GetClearGroupTemplates(),
		}})
	return call(p, err, templateMsg)
}

// PreviewAccountCode показывает результат шаблонов без создания счетов.
func (s *Settings) PreviewAccountCode(ctx context.Context,
	req *ledgerv1.PreviewAccountCodeRequest) (*ledgerv1.PreviewAccountCodeResponse, error) {
	pid, err := id[shared.PurposeID]("purpose_id", req.GetPurposeId())
	if err != nil {
		return nil, mapErr(err)
	}
	cid, err := id[shared.CommodityID]("commodity_id", req.GetCommodityId())
	if err != nil {
		return nil, mapErr(err)
	}
	pv, err := s.qry.PreviewAccountCode(ctx, shared.PurposeKind(req.GetPurposeKind()), pid, cid)
	return call(pv, err, func(pv chart.Preview) *ledgerv1.PreviewAccountCodeResponse {
		return &ledgerv1.PreviewAccountCodeResponse{GroupCode: string(pv.GroupCode), GroupName: string(pv.GroupName),
			ItemCode: string(pv.ItemCode), ItemName: string(pv.ItemName)}
	})
}
