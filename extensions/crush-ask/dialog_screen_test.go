package crushask

import "testing"

func TestScreenInputSubmitsChoice(t *testing.T) {
	s := &screen{model: newModel(sample(false))}
	if len(s.Render(40)) == 0 {
		t.Fatal("empty screen")
	}

	result, err := s.HandleInput("\r")
	if err != nil || !result.Done || s.model.answers()[0].Choices[0] != "A" {
		t.Fatalf("result = %#v, %v", result, err)
	}
}
