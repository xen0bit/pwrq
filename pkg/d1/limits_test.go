package d1

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestMaxTokensFromEnv(t *testing.T) {
	for _, c := range []struct {
		env  string
		want int
	}{
		{"", MaxRowTokens},
		{"8192", 8192},
		{"not a number", MaxRowTokens},
		{"-5", MaxRowTokens},
		{"0", MaxRowTokens},
		// The ceiling only lowers: past MaxRowTokens the model's answers are
		// not trusted, whatever the memory.
		{"1000000", MaxRowTokens},
	} {
		t.Setenv("PWRQ_D1_MAX_TOKENS", c.env)
		m := &Model{}
		m.SetMaxTokens(OptionsFromEnv().MaxTokens)
		if got := m.MaxTokens(); got != c.want {
			t.Errorf("PWRQ_D1_MAX_TOKENS=%q: ceiling %d, want %d", c.env, got, c.want)
		}
	}
}

// The ceiling is not part of the shared model's key: changing it must not
// reload the weights, so it is read from the model at each Ask.
func TestMaxTokensIsNotInTheSharedKey(t *testing.T) {
	if keyOf(Options{MaxTokens: 100}) != keyOf(Options{}) {
		t.Fatal("MaxTokens changes the shared key, so changing it reloads the model")
	}
}

func TestOutOfMemoryIsExplained(t *testing.T) {
	m := &Model{info: Info{Device: GPU}}
	// The error dbox's eval runner hit (heldout4, 2026-12-02).
	raw := errors.New("Non-zero status code returned while running MultiHeadAttention node. Name:'/model/layers.2/attn/MultiHeadAttention' Status Message: /onnxruntime_src/onnxruntime/core/framework/bfc_arena.cc:360 void* onnxruntime::BFCArena::AllocateRawInternal(size_t, bool, onnxruntime::Stream*) Failed to allocate memory for requested buffer of size 2361370624")
	err := m.outOfMemory(fmt.Errorf("decoder: %w", raw), 40000, "row")
	if !errors.Is(err, ErrOutOfMemory) {
		t.Fatalf("%v is not ErrOutOfMemory", err)
	}
	if !errors.Is(err, raw) {
		t.Fatalf("%v lost ONNX Runtime's error", err)
	}
	for _, want := range []string{"40000-token row", "on the gpu", "PWRQ_D1_MAX_TOKENS", "SetSize", "device cpu"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not mention %q", err, want)
		}
	}

	other := errors.New("decoder: invalid input shape")
	if got := m.outOfMemory(other, 10, "row"); got != other {
		t.Fatalf("an unrelated error became %v", got)
	}
}
