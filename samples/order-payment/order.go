// 注文の支払いと取り消し。furumoの見本の実装。
//
// spec/ のfurumospecに書いた振る舞いを、そのまま実装している。
// コメントの「furumo: 名前 #ハッシュ」は、furumospecの項目を参照するマーカー。
package orderpayment

import "errors"

// 注文の状況。
type Status string

const (
	Accepted  Status = "受付済み"
	Charging  Status = "請求中"
	Paid      Status = "支払い済み"
	Refunding Status = "返金中"
	Cancelled Status = "取り消し済み"
)

type Order struct {
	Status Status
}

// 決済のサービス。
type Payment interface {
	Charge(o *Order) error
	Refund(o *Order) error
}

// 決済が返す失敗。
var (
	ErrCardDeclined = errors.New("カードが使えない")
	ErrUnreachable  = errors.New("通信できない")
	ErrUnknown      = errors.New("成否が分からない")
)

// entryが返す結果。Failは、failとして返したもの。
type Result struct {
	Name string
	Fail bool
}

type Server struct {
	Payment Payment
}

// furumo: 注文サーバー.支払う #6a1990
func (s *Server) Pay(o *Order) Result {
	switch o.Status {
	case Paid:
		// furumo: 注文サーバー.支払う.支払い済みだった #503351
		return Result{Name: "支払い済みだった"}
	case Charging:
		// furumo: 注文サーバー.支払う.支払いの途中 #23170f
		return Result{Name: "支払いの途中", Fail: true}
	case Refunding, Cancelled:
		// furumo: 注文サーバー.支払う.取り消されている #941fd2
		return Result{Name: "取り消されている", Fail: true}
	}
	o.Status = Charging
	// furumo: 注文サーバー.支払う > 決済.請求する #821fad
	switch err := s.Payment.Charge(o); {
	case errors.Is(err, ErrCardDeclined):
		o.Status = Accepted
		// furumo: 注文サーバー.支払う.カードが使えない #1dfb05
		return Result{Name: "カードが使えない", Fail: true}
	case errors.Is(err, ErrUnreachable):
		o.Status = Accepted
		// furumo: 注文サーバー.支払う.一時的に利用できない #dd965d
		return Result{Name: "一時的に利用できない", Fail: true}
	case err != nil:
		// 請求できたかどうかが分からない。注文は請求中のまま残す。
		// furumo: 注文サーバー.支払う.支払いの成否が分からない #0b5da9
		return Result{Name: "支払いの成否が分からない", Fail: true}
	}
	o.Status = Paid
	// furumo: 注文サーバー.支払う.支払えた #6fb75c
	return Result{Name: "支払えた"}
}

// furumo: 注文サーバー.取り消す #d0302b
func (s *Server) Cancel(o *Order) Result {
	switch o.Status {
	case Cancelled:
		// furumo: 注文サーバー.取り消す.取り消し済みだった #4f3cbb
		return Result{Name: "取り消し済みだった"}
	case Accepted:
		o.Status = Cancelled
		// furumo: 注文サーバー.取り消す.取り消した #07a86f
		return Result{Name: "取り消した"}
	case Charging:
		// furumo: 注文サーバー.取り消す.支払いの途中 #23170f
		return Result{Name: "支払いの途中", Fail: true}
	case Refunding:
		// furumo: 注文サーバー.取り消す.取り消しの途中 #b6b218
		return Result{Name: "取り消しの途中", Fail: true}
	}
	o.Status = Refunding
	switch err := s.Payment.Refund(o); {
	case errors.Is(err, ErrUnreachable):
		o.Status = Paid
		// furumo: 注文サーバー.取り消す.一時的に利用できない #dd965d
		return Result{Name: "一時的に利用できない", Fail: true}
	case err != nil:
		// 返金できたかどうかが分からない。注文は返金中のまま残す。
		// furumo: 注文サーバー.取り消す.返金の成否が分からない #c721af
		return Result{Name: "返金の成否が分からない", Fail: true}
	}
	o.Status = Cancelled
	// furumo: 注文サーバー.取り消す.返金して取り消した #bccac6
	return Result{Name: "返金して取り消した"}
}
