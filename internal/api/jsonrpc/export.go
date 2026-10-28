package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/export"
)

// Export реализует ledgerv1.ExportServiceServer.
type Export struct{ qry *queries.Exporter }

var _ ledgerv1.ExportServiceServer = (*Export)(nil)

// NewExport создаёт адаптер ExportService.
func NewExport(qry *queries.Exporter) *Export { return &Export{qry: qry} }

// Export выгружает операции за период в файл на стороне сервера.
func (e *Export) Export(ctx context.Context, req *ledgerv1.ExportRequest) (*ledgerv1.ExportResponse, error) {
	from, err := dateOf("date_from", req.GetDateFrom())
	if err != nil {
		return nil, mapErr(err)
	}
	to, err := dateOf("date_to", req.GetDateTo())
	if err != nil {
		return nil, mapErr(err)
	}
	format, err := export.ParseFormat(req.GetFormat())
	if err != nil {
		return nil, mapErr(err)
	}
	res, err := e.qry.Export(ctx, from, to, format, req.GetPath(), req.GetZip())
	return call(res, err, func(r queries.ExportResult) *ledgerv1.ExportResponse {
		return &ledgerv1.ExportResponse{Path: r.Path, Transactions: r.Transactions, BytesWritten: r.BytesWritten, Info: exportInfoMsg(r.Info)}
	})
}

func exportInfoMsg(i export.Info) *ledgerv1.ExportInfo {
	return &ledgerv1.ExportInfo{AppVersion: i.AppVersion, SchemaVersion: int32(i.SchemaVersion),
		ExportFormatVersion: int32(i.FormatVersion), ExportedAt: int64(i.ExportedAt), DateFrom: int32(i.DateFrom),
		DateTo: int32(i.DateTo), Language: string(i.Language), BaseCommodityId: int64(i.BaseCommodityID),
		BaseCommodityCode: string(i.BaseCommodityCode)}
}
