package ccproto

import "testing"

func TestNewRequestID_IsShortAndFresh(t *testing.T) {
	a, b := newRequestID(), newRequestID()
	if a == b || a == "" || len(a) > 13 {
		t.Errorf("ids = %q %q", a, b)
	}
}

func TestMarshalFrame_DoesNotEscapeHTML(t *testing.T) {
	got, err := marshalFrame(map[string]string{"a": "<&>"})
	if err != nil || string(got) != `{"a":"<&>"}` {
		t.Errorf("frame = %s, %v", got, err)
	}
}
