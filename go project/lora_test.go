package main

import "testing"

func argIndex(args []string, key string) int {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key {
			return i
		}
	}
	return -1
}

func requireArg(t *testing.T, args []string, key, want string) {
	t.Helper()
	i := argIndex(args, key)
	if i < 0 {
		t.Fatalf("missing %s in %v", key, args)
	}
	if args[i+1] != want {
		t.Fatalf("%s = %q, want %q (args: %v)", key, args[i+1], want, args)
	}
}

func TestLoraArgsTurboRef2V(t *testing.T) {
	opt := loraOption{
		File:  "minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors",
		Steps: 4, Shift: "12/3", Sampler: "euler", Weight: ":1.0",
	}
	args := loraArgs(opt)
	requireArg(t, args, "--lora", opt.File+":1.0")
	requireArg(t, args, "--steps", "4")
	requireArg(t, args, "--shift", "12/3")
	requireArg(t, args, "--sampler", "euler")
	if argIndex(args, "--knots") >= 0 {
		t.Fatalf("4-step Ref2V must not pass knots: %v", args)
	}
}

func TestLoraArgsTurboFL2V(t *testing.T) {
	opt := loraOption{
		File:  "minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors",
		Steps: 8, Shift: "6/3", Knots: knots8Step, Sampler: "euler", Weight: ":1.0",
	}
	args := loraArgs(opt)
	requireArg(t, args, "--lora", opt.File+":1.0")
	requireArg(t, args, "--knots", knots8Step)
	requireArg(t, args, "--shift", "6/3")
	if argIndex(args, "--steps") >= 0 {
		t.Fatalf("8-step FL2V uses knots, not --steps: %v", args)
	}
}

func TestLoraArgsTurboFL2V4Step768(t *testing.T) {
	opt := loraOption{
		File:  lora4StepFL768,
		Steps: 4, Shift: "6/3", Knots: knots4StepFL768, Sampler: "euler", Weight: ":1.0",
	}
	args := loraArgs(opt)
	requireArg(t, args, "--lora", opt.File+":1.0")
	requireArg(t, args, "--knots", knots4StepFL768)
	requireArg(t, args, "--shift", "6/3")
	if argIndex(args, "--steps") >= 0 {
		t.Fatalf("4-step 768p FL2V uses knots, not --steps: %v", args)
	}
}

func TestLoraArgsNative(t *testing.T) {
	args := loraArgs(loraOption{})
	requireArg(t, args, "--lora", "none")
	requireArg(t, args, "--steps", "25")
	requireArg(t, args, "--shift", "6/3")
}

func TestLoraProfileFiltering(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		wantOK bool
	}{
		{"minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors", modeRef, true},
		{"minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors", modeFL, false},
		{"minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors", modeFL, true},
		{"minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors", modeRef, false},
		{lora4StepFL768, modeFL, true},
		{lora4StepFL768, modeRef, false},
		{"qwen-image-edit-2511-multiple-angles-lora.safetensors", modeRef, false},
		{"uso-flux1-dit-lora-v1.safetensors", modeFL, false},
	}
	for _, c := range cases {
		_, ok := matchLoraProfile(c.name, c.mode)
		if ok != c.wantOK {
			t.Errorf("matchLoraProfile(%q, %q) ok=%v, want %v", c.name, c.mode, ok, c.wantOK)
		}
	}
}

func TestLoraProfileImageMode(t *testing.T) {
	// Stills run on the FL2VA checkpoint, so the FL2V distillers apply.
	for _, name := range []string{lora8Step, lora4StepFL768} {
		if _, ok := matchLoraProfile(name, modeImg); !ok {
			t.Errorf("%s should accelerate still images", name)
		}
		if _, ok := matchLoraProfile(name, modeFL); !ok {
			t.Errorf("%s should still be offered for FL2V", name)
		}
	}
	// The Ref2V distiller does not belong to the image tab.
	if _, ok := matchLoraProfile(lora4Step, modeImg); ok {
		t.Errorf("%s must not be offered for still images", lora4Step)
	}
	if _, ok := matchLoraProfile(lora4Step, modeRef); !ok {
		t.Errorf("%s should stay available for Ref2V", lora4Step)
	}
}

func TestLoraProfileFL2V4Step768(t *testing.T) {
	p, ok := matchLoraProfile(lora4StepFL768, modeFL)
	if !ok {
		t.Fatal("4-step 768p FL2V LoRA did not match a profile")
	}
	if p.Steps != 4 || p.Shift != "6/3" || p.Knots != knots4StepFL768 {
		t.Fatalf("profile = steps %d, shift %q, knots %q; want 4, 6/3, %q", p.Steps, p.Shift, p.Knots, knots4StepFL768)
	}
	if p.Recommended {
		t.Fatal("8-step profile should stay the recommended default")
	}
}
