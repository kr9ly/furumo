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
	Cancelled Status = "取消済み"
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
	ErrCardDeclined = errors.New("カード利用不可")
	ErrUnreachable  = errors.New("通信エラー")
	ErrUnknown      = errors.New("結果不明")
)

// entryが返す結果。Failは、failとして返したもの。
type Result struct {
	Name string
	Fail bool
}

type Server struct {
	Payment Payment
}

// furumo: 注文サーバー.支払う #6b3a79
func (s *Server) Pay(o *Order) Result {
	switch o.Status {
	case Paid:
		// furumo: 注文サーバー.支払う.支払い済み #cabaa5
		return Result{Name: "支払い済み"}
	case Charging:
		// furumo: 注文サーバー.支払う.支払い処理中 #140f48
		return Result{Name: "支払い処理中", Fail: true}
	case Refunding, Cancelled:
		// furumo: 注文サーバー.支払う.注文取消済み #0ed31c
		return Result{Name: "注文取消済み", Fail: true}
	}
	o.Status = Charging
	// furumo: 注文サーバー.支払う > 決済.請求する #1c2510
	switch err := s.Payment.Charge(o); {
	case errors.Is(err, ErrCardDeclined):
		o.Status = Accepted
		// furumo: 注文サーバー.支払う.カード利用不可 #2a768d
		return Result{Name: "カード利用不可", Fail: true}
	case errors.Is(err, ErrUnreachable):
		o.Status = Accepted
		// furumo: 注文サーバー.支払う.一時利用不可 #c636de
		return Result{Name: "一時利用不可", Fail: true}
	case err != nil:
		// 請求できたかどうかが分からない。注文は請求中のまま残す。
		// furumo: 注文サーバー.支払う.支払い結果不明 #2da72f
		return Result{Name: "支払い結果不明", Fail: true}
	}
	o.Status = Paid
	// furumo: 注文サーバー.支払う.支払い完了 #2e84ac
	return Result{Name: "支払い完了"}
}

// furumo: 注文サーバー.取り消す #72ecf9
func (s *Server) Cancel(o *Order) Result {
	switch o.Status {
	case Cancelled:
		// furumo: 注文サーバー.取り消す.取消済み #95aea4
		return Result{Name: "取消済み"}
	case Accepted:
		o.Status = Cancelled
		// furumo: 注文サーバー.取り消す.取消完了 #0b2e47
		return Result{Name: "取消完了"}
	case Charging:
		// furumo: 注文サーバー.取り消す.支払い処理中 #140f48
		return Result{Name: "支払い処理中", Fail: true}
	case Refunding:
		// furumo: 注文サーバー.取り消す.取消処理中 #e994cf
		return Result{Name: "取消処理中", Fail: true}
	}
	o.Status = Refunding
	switch err := s.Payment.Refund(o); {
	case errors.Is(err, ErrUnreachable):
		o.Status = Paid
		// furumo: 注文サーバー.取り消す.一時利用不可 #c636de
		return Result{Name: "一時利用不可", Fail: true}
	case err != nil:
		// 返金できたかどうかが分からない。注文は返金中のまま残す。
		// furumo: 注文サーバー.取り消す.返金結果不明 #ddea4a
		return Result{Name: "返金結果不明", Fail: true}
	}
	o.Status = Cancelled
	// furumo: 注文サーバー.取り消す.返金取消完了 #043748
	return Result{Name: "返金取消完了"}
}
