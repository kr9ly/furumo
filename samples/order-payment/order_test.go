package orderpayment

import "testing"

// 決まった結果を返す決済。呼び出された回数を数える。
type fakePayment struct {
	chargeErr, refundErr error
	charged, refunded    int
}

func (p *fakePayment) Charge(*Order) error { p.charged++; return p.chargeErr }
func (p *fakePayment) Refund(*Order) error { p.refunded++; return p.refundErr }

// テストケース1件。用意するものは、注文の状況と、決済が返すもの。確かめるものは、返す結果と、注文の状況と、決済の呼び出し。
type testCase struct {
	status    Status
	payment   fakePayment
	want      Result
	after     Status
	charged   int
	refunded  int
	operation func(*Server, *Order) Result
}

func (tc testCase) run(t *testing.T) {
	t.Helper()
	o := &Order{Status: tc.status}
	p := tc.payment
	if got := tc.operation(&Server{Payment: &p}, o); got != tc.want {
		t.Errorf("結果= %v, want %v", got, tc.want)
	}
	if o.Status != tc.after {
		t.Errorf("注文の状況= %s, want %s", o.Status, tc.after)
	}
	if p.charged != tc.charged || p.refunded != tc.refunded {
		t.Errorf("請求%d回、返金%d回, want 請求%d回、返金%d回", p.charged, p.refunded, tc.charged, tc.refunded)
	}
}

var pay = (*Server).Pay
var cancel = (*Server).Cancel

// furumo: 注文の代金を支払う.代金を支払う #0b6388
func TestPay(t *testing.T) {
	testCase{status: Accepted, want: Result{Name: "支払えた"}, after: Paid, charged: 1, operation: pay}.run(t)
}

// furumo: 注文の代金を支払う.カードが使えず支払えない #7fdebd
func TestPayCardDeclined(t *testing.T) {
	testCase{status: Accepted, payment: fakePayment{chargeErr: ErrCardDeclined}, want: Result{"カードが使えない", true}, after: Accepted, charged: 1, operation: pay}.run(t)
}

// furumo: 注文の代金を支払う.決済に通信できず支払えない #284b03
func TestPayUnreachable(t *testing.T) {
	testCase{status: Accepted, payment: fakePayment{chargeErr: ErrUnreachable}, want: Result{"一時的に利用できない", true}, after: Accepted, charged: 1, operation: pay}.run(t)
}

// furumo: 注文の代金を支払う.支払い済みの注文をもう一度支払う #ddced5
func TestPayAgain(t *testing.T) {
	testCase{status: Paid, want: Result{Name: "支払い済みだった"}, after: Paid, operation: pay}.run(t)
}

// furumo: 注文の代金を支払う.支払いの途中の注文は支払えない #2ef493
func TestPayWhileCharging(t *testing.T) {
	testCase{status: Charging, want: Result{"支払いの途中", true}, after: Charging, operation: pay}.run(t)
}

// furumo: 注文の代金を支払う.取り消された注文は支払えない #0638bf
func TestPayCancelled(t *testing.T) {
	testCase{status: Cancelled, want: Result{"取り消されている", true}, after: Cancelled, operation: pay}.run(t)
	testCase{status: Refunding, want: Result{"取り消されている", true}, after: Refunding, operation: pay}.run(t)
}

// furumo: 注文を取り消す.支払う前の注文を取り消す #ccd878
func TestCancelBeforePay(t *testing.T) {
	testCase{status: Accepted, want: Result{Name: "取り消した"}, after: Cancelled, operation: cancel}.run(t)
}

// furumo: 注文を取り消す.支払った注文を返金して取り消す #281c89
func TestCancelWithRefund(t *testing.T) {
	testCase{status: Paid, want: Result{Name: "返金して取り消した"}, after: Cancelled, refunded: 1, operation: cancel}.run(t)
}

// furumo: 注文を取り消す.決済に通信できず取り消せない #ba1858
func TestCancelUnreachable(t *testing.T) {
	testCase{status: Paid, payment: fakePayment{refundErr: ErrUnreachable}, want: Result{"一時的に利用できない", true}, after: Paid, refunded: 1, operation: cancel}.run(t)
}

// furumo: 注文を取り消す.取り消し済みの注文をもう一度取り消す #25089b
func TestCancelAgain(t *testing.T) {
	testCase{status: Cancelled, want: Result{Name: "取り消し済みだった"}, after: Cancelled, operation: cancel}.run(t)
}

// furumo: 注文を取り消す.支払いの途中の注文は取り消せない #d12b7a
func TestCancelWhileCharging(t *testing.T) {
	testCase{status: Charging, want: Result{"支払いの途中", true}, after: Charging, operation: cancel}.run(t)
}

// furumo: 注文を取り消す.取り消しの途中の注文は取り消せない #4a7fa7
func TestCancelWhileRefunding(t *testing.T) {
	testCase{status: Refunding, want: Result{"取り消しの途中", true}, after: Refunding, operation: cancel}.run(t)
}
