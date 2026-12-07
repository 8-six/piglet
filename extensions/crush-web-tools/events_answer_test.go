package crushwebtools

import "testing"

func TestDeliverReachesOnlyTheWaitingCall(t *testing.T) {
	a := &answers{waiting: map[string]chan Answer{"c1": make(chan Answer, 1)}}

	a.deliver(Answer{ToolCallID: "other", Handled: true})
	a.deliver(Answer{ToolCallID: "c1", Handled: true, Text: "r"})

	select {
	case got := <-a.waiting["c1"]:
		if got.Text != "r" {
			t.Errorf("delivered %+v", got)
		}
	default:
		t.Fatal("nothing delivered")
	}
}
