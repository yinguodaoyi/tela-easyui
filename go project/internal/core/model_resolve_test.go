package core

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func argValue(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

func argValues(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

func hasFlagToken(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func assertAbsFile(t *testing.T, label, got, want string) {
	t.Helper()
	if got == "" || !filepath.IsAbs(got) || !FileExists(got) {
		t.Fatalf("%s = %q: must be an existing absolute file", label, got)
	}
	if want != "" && !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
}

func writeTokenizerStub(t *testing.T, work string) string {
	t.Helper()
	dir := filepath.Join(work, "assets", "qwen2-tokenizer")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vocab.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCrossDriveModelPathsResolveWithoutFlatModels(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	comfy := filepath.Join(root, "comfy-empty")
	for _, sub := range []string{"diffusion_models", "text_encoders", "vae", "loras"} {
		if err := os.MkdirAll(filepath.Join(work, "models", sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(comfy, 0o755); err != nil {
		t.Fatal(err)
	}
	tokDir := writeTokenizerStub(t, work)

	// All weights live only in deep non-standard folders outside any model root.
	nested := filepath.Join(root, "other-drive-messy", "ComfyUI_old", "custom_nodes", "deep", "weights")
	ckptRef := writeScanStub(t, nested, "checkpoints_h3/minimax-h3-ref2va-int4.safetensors")
	ckptFL := writeScanStub(t, nested, "checkpoints_h3/minimax_h3_fl2va_pruned_int8_convrot.safetensors")
	te := writeScanStub(t, nested, "clip_stuff/qwen3vl_32b_minimax_h3_int4.safetensors")
	vvae := writeScanStub(t, nested, "vae_stuff/minimax_h3_video_vae_int8_convrot.safetensors")
	av := writeScanStub(t, nested, "vae_stuff/minimax_h3_audio_vae_fp32.safetensors")

	scan := ScanModelRoots([]string{nested}, nil)
	s := Settings{
		WorkDir:        work,
		ComfyModelsDir: comfy,
		ModelPaths:     MergeModelPaths(nil, scan.Found),
	}

	assertAbsFile(t, "FindTextEncoder", FindTextEncoder(s), te)
	assertAbsFile(t, "FindAudioVAE", FindAudioVAE(s), av)
	vd, okD := FindVideoVAEDecode(s)
	ve, okE := FindVideoVAEEnc(s)
	if !okD || !okE {
		t.Fatalf("video VAE resolve failed: %v %v", okD, okE)
	}
	assertAbsFile(t, "FindVideoVAEDecode", vd, vvae)
	assertAbsFile(t, "FindVideoVAEEnc", ve, vvae)

	if got := FindModelFile(s, "diffusion_models", CheckpointRef2VA); got != ckptRef {
		t.Fatalf("FindModelFile Ref2VA family fallback = %q, want %q", got, ckptRef)
	}
	if fam, ok := h3DiTFamily("minimax-h3-ref2va-int4.safetensors"); !ok || fam != CheckpointRef2VA {
		t.Fatalf("h3DiTFamily(minimax-h3-ref2va-int4) = (%q, %v)", fam, ok)
	}

	unrec := DoctorUnrecognizedAssets(s, false, false, false, "", false, false)
	for _, m := range ModelCatalog(false) {
		if m.Optional {
			continue
		}
		if !ModelPresent(s, m) {
			t.Errorf("ModelPresent(%s) = false, want true", m.Name)
		}
		if ModelDoctorVisible(s, m) {
			t.Errorf("ModelDoctorVisible(%s) should be false for ModelPaths-only weights", m.Name)
		}
		foundInUnrec := false
		for _, u := range unrec {
			if u.Name == m.Name {
				foundInUnrec = true
			}
		}
		if !foundInUnrec {
			t.Errorf("DoctorUnrecognizedAssets missing cross-drive-only %s", m.Name)
		}
	}
	if miss := MissingAssets(s, false, false, false, "", false, false); len(miss) != 0 {
		t.Fatalf("MissingAssets must be empty when all required weights resolve: %+v", miss)
	}
	// Nothing was linked or copied into WorkDir/models or comfy.
	entries, _ := os.ReadDir(filepath.Join(work, "models", "vae"))
	if len(entries) != 0 {
		t.Fatalf("work models/vae unexpectedly populated: %v", entries)
	}

	args, err := BuildComponentArgs(s, ComponentOptions{CheckpointPath: ckptRef, NeedAudio: true})
	if err != nil {
		t.Fatalf("BuildComponentArgs: %v", err)
	}
	assertAbsFile(t, "--text-encoder", argValue(args, "--text-encoder"), te)
	assertAbsFile(t, "--video-vae", argValue(args, "--video-vae"), vvae)
	assertAbsFile(t, "--video-vae-decode", argValue(args, "--video-vae-decode"), vvae)
	assertAbsFile(t, "--audio-vae", argValue(args, "--audio-vae"), av)
	if tok := argValue(args, "--tokenizer"); tok != tokDir {
		t.Fatalf("--tokenizer = %q, want %q", tok, tokDir)
	}
	quants := argValues(args, "--quant")
	if !containsStr(quants, "dit=w4a8") {
		t.Fatalf("expected dit=w4a8 for INT4 checkpoint, got %v", quants)
	}
	for _, q := range quants {
		if strings.Contains(q, ",") || !strings.Contains(q, "=") {
			t.Fatalf("invalid --quant value %q", q)
		}
	}
	ckArg := FindModelFile(s, "diffusion_models", "minimax-h3-ref2va-int4.safetensors")
	assertAbsFile(t, "ckpt arg path", ckArg, ckptRef)
	assertAbsFile(t, "ckptFL exact path", FindModelFile(s, "diffusion_models", CheckpointFL2VA), ckptFL)
}

func containsStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestVideoVAEQuantAndImageVAEAndLoRAs(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	writeTokenizerStub(t, work)
	nested := filepath.Join(root, "scattered")
	te := writeScanStub(t, nested, "a/qwen3vl_32b_minimax_h3_int4.safetensors")
	fpVAE := writeScanStub(t, nested, "b/minimax_h3_video_vae_fp16.safetensors")
	imgVAE := writeScanStub(t, nested, "c/ostris_h3_image_vae_fp16.safetensors")
	anyRef := writeScanStub(t, nested, "d/anyflow2_h3_ref2va_33b_4step_comfyui_bf16.safetensors")
	anyFL := writeScanStub(t, nested, "e/anyflow2_h3_t2va_33b_4step.safetensors")
	pika := writeScanStub(t, nested, "f/pika_h3_flex_ref2va.safetensors")

	// Non-H3 distractors that must never be picked as components.
	writeScanStub(t, nested, "g/qwen_image_edit_2511_bf16.safetensors")
	writeScanStub(t, nested, "h/flux-2-klein-base-4b.safetensors")
	writeScanStub(t, nested, "i/qwen3vl_32b_awq.safetensors") // no minimax
	writeScanStub(t, nested, "j/qwen3vl_32b_minimax_h3_int4.gguf")
	writeScanStub(t, nested, "k/taeh3_decoder.safetensors")
	writeScanStub(t, nested, "l/minimax_h3_video_vae_lora.safetensors")

	scan := ScanModelRoots([]string{nested}, nil)
	for _, bad := range []string{
		"qwen_image_edit_2511_bf16.safetensors",
		"flux-2-klein-base-4b.safetensors",
		"qwen3vl_32b_awq.safetensors",
		"taeh3_decoder.safetensors",
		"minimax_h3_video_vae_lora.safetensors",
	} {
		if _, ok := scan.Found[ModelKey(bad)]; ok {
			t.Errorf("scanner must reject non-component %s", bad)
		}
	}
	for _, lora := range []string{
		"anyflow2_h3_ref2va_33b_4step_comfyui_bf16.safetensors",
		"anyflow2_h3_t2va_33b_4step.safetensors",
		"pika_h3_flex_ref2va.safetensors",
	} {
		if _, ok := scan.Found[ModelKey(lora)]; !ok {
			t.Errorf("scanner must recognize H3 LoRA %s", lora)
		}
	}

	s := Settings{WorkDir: work, ModelPaths: scan.Found}
	if got := FindTextEncoder(s); got != te {
		t.Fatalf("FindTextEncoder = %q, want %q", got, te)
	}
	if got := FindImageVAE(s); got != imgVAE {
		t.Fatalf("FindImageVAE = %q, want %q", got, imgVAE)
	}
	if got, _ := FindVideoVAEDecode(s); got != fpVAE {
		t.Fatalf("FindVideoVAEDecode = %q, want fp16 %q", got, fpVAE)
	}
	args, err := BuildComponentArgs(s, ComponentOptions{NeedAudio: false})
	if err != nil {
		t.Fatalf("BuildComponentArgs: %v", err)
	}
	if argValue(args, "--audio-vae") != "" {
		t.Fatalf("no audio VAE present; --audio-vae must be omitted: %v", args)
	}
	if got := argValue(args, "--image-vae"); got != imgVAE {
		t.Fatalf("--image-vae = %q, want %q", got, imgVAE)
	}
	quants := argValues(args, "--quant")
	if !containsStr(quants, "vae-video-enc=fp16") || !containsStr(quants, "vae-video-dec=fp16") {
		t.Fatalf("fp16 video VAE must emit enc/dec fp16 quant flags: %v", quants)
	}

	// LoRA token lookup resolves via FindModelFile too.
	if got := FindModelFile(s, "loras", "anyflow2_h3_ref2va_33b_4step"); got != anyRef {
		t.Fatalf("FindModelFile anyflow ref = %q, want %q", got, anyRef)
	}
	if got := FindModelFile(s, "loras", "pika_h3_flex_ref2va"); got != pika {
		t.Fatalf("FindModelFile pika = %q, want %q", got, pika)
	}
	if got := FindModelFile(s, "loras", "anyflow2_h3_t2va_33b_4step"); got != anyFL {
		t.Fatalf("FindModelFile anyflow t2va = %q, want %q", got, anyFL)
	}

	// Adding an int8 video VAE outranks FP16 (videoVAERank 0 < 1) and drops fp16 quant.
	int8VAE := writeScanStub(t, nested, "m/minimax_h3_video_vae_int8_convrot.safetensors")
	s.ModelPaths[ModelKey("minimax_h3_video_vae_int8_convrot.safetensors")] = int8VAE
	if got, _ := FindVideoVAEDecode(s); got != int8VAE {
		t.Fatalf("int8 VAE should beat fp16 VAE: got %q want %q", got, int8VAE)
	}
	args2, err := BuildComponentArgs(s, ComponentOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if containsStr(argValues(args2, "--quant"), "vae-video-enc=fp16") ||
		containsStr(argValues(args2, "--quant"), "vae-video-dec=fp16") {
		t.Fatalf("int8 VAE must not emit fp16 quant: %v", args2)
	}
}

func TestModelPresentMatchesBuildComponentArgs(t *testing.T) {
	root := t.TempDir()
	basePaths := map[string]string{}
	nested := filepath.Join(root, "ext")
	basePaths[ModelKey(Int4Encoder)] = writeScanStub(t, nested, "te/"+Int4Encoder)
	basePaths[ModelKey(VideoVAE)] = writeScanStub(t, nested, "v/"+VideoVAE)
	basePaths[ModelKey(AudioVAE)] = writeScanStub(t, nested, "a/"+AudioVAE)

	cases := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string // substring of BuildComponentArgs(NeedAudio:true) error, "" = success
	}{
		{"all present", func(m map[string]string) {}, ""},
		{"missing TE", func(m map[string]string) { delete(m, ModelKey(Int4Encoder)) }, "text encoder not found"},
		{"non-H3 TE only", func(m map[string]string) {
			delete(m, ModelKey(Int4Encoder))
			m["other.safetensors"] = writeScanStub(t, nested, "te/qwen3vl_32b_int4.safetensors")
		}, "text encoder not found"},
		{"missing video VAE", func(m map[string]string) { delete(m, ModelKey(VideoVAE)) }, "video VAE not found"},
		{"taeh3 not video VAE", func(m map[string]string) {
			delete(m, ModelKey(VideoVAE))
			m["taeh3_decoder.safetensors"] = writeScanStub(t, nested, "v/taeh3_decoder.safetensors")
		}, "video VAE not found"},
		{"missing audio VAE", func(m map[string]string) { delete(m, ModelKey(AudioVAE)) }, "audio VAE not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mp := make(map[string]string, len(basePaths))
			for k, v := range basePaths {
				mp[k] = v
			}
			tc.mutate(mp)
			s := Settings{WorkDir: filepath.Join(root, "work-empty"), ModelPaths: mp}

			tePresent := ModelPresent(s, ModelAsset{Kind: "text_encoders", Name: Int4Encoder})
			vPresent := ModelPresent(s, ModelAsset{Kind: "vae", Name: VideoVAE})
			aPresent := ModelPresent(s, ModelAsset{Kind: "vae", Name: AudioVAE})

			_, errAudio := BuildComponentArgs(s, ComponentOptions{NeedAudio: true})
			_, errNoAudio := BuildComponentArgs(s, ComponentOptions{NeedAudio: false})

			if tc.wantErr == "" {
				if errAudio != nil || errNoAudio != nil {
					t.Fatalf("expected success, got audio=%v noAudio=%v", errAudio, errNoAudio)
				}
			} else {
				if errAudio == nil || !strings.Contains(errAudio.Error(), tc.wantErr) {
					t.Fatalf("BuildComponentArgs(NeedAudio:true) err = %v, want substring %q", errAudio, tc.wantErr)
				}
			}
			if tePresent != (FindTextEncoder(s) != "") {
				t.Fatalf("ModelPresent(TE)=%v disagrees with FindTextEncoder", tePresent)
			}
			// Presence of each catalog asset must agree with component CLI resolvability:
			// when all three are present BuildComponentArgs(NeedAudio:true) succeeds, and
			// whenever it fails on a component, that component's ModelPresent is false.
			if errAudio != nil {
				switch tc.wantErr {
				case "text encoder not found":
					if tePresent {
						t.Fatal("TE ModelPresent true but BuildComponentArgs failed on TE")
					}
				case "video VAE not found":
					if vPresent {
						t.Fatal("VideoVAE ModelPresent true but BuildComponentArgs failed on VAE")
					}
				case "audio VAE not found":
					if aPresent {
						t.Fatal("AudioVAE ModelPresent true but BuildComponentArgs failed on audio VAE")
					}
				}
			}
			// Without audio requirement, missing audio VAE alone must not block.
			if tePresent && vPresent && errNoAudio != nil {
				t.Fatalf("NeedAudio=false must succeed when TE+video VAE present: %v", errNoAudio)
			}
		})
	}
}

func TestLinkDiscoveredModelsPrecisionAndNeverTouchesComfy(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	comfy := filepath.Join(root, "comfy-models")
	if err := os.MkdirAll(filepath.Join(comfy, "vae"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Settings{WorkDir: work, ComfyModelsDir: comfy}

	fpVAE := writeScanStub(t, root, "src/deep/minimax_h3_video_vae_fp16.safetensors")
	nvfp4 := writeScanStub(t, root, "src/deep2/qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors")
	int4DiT := writeScanStub(t, root, "src/deep3/minimax_h3_ref2va_int4.safetensors")
	found := map[string]string{
		ModelKey(fpVAE):   fpVAE,
		ModelKey(nvfp4):   nvfp4,
		ModelKey(int4DiT): int4DiT,
	}

	// Direct canonicalAliasFor safety checks.
	if got := canonicalAliasFor(fpVAE, modelKind{subdir: "vae", canonical: VideoVAE}); got != "" {
		t.Fatalf("fp16 VAE canonical alias = %q, want empty", got)
	}
	if got := canonicalAliasFor(nvfp4, modelKind{subdir: "text_encoders", canonical: Int4Encoder}); got == Int4Encoder || (got != "" && got != NVFP4Encoder) {
		t.Fatalf("nvfp4 TE must only alias to NVFP4Encoder (never Int4Encoder): %q", got)
	}
	if got := canonicalAliasFor(int4DiT, modelKind{subdir: "diffusion_models", canonical: CheckpointRef2VA}); got != "" {
		t.Fatalf("int4 DiT must not alias to int8 canonical: %q", got)
	}

	linked, skipped := LinkDiscoveredModels(s, found)
	if len(skipped) != 0 {
		t.Fatalf("same-volume links should not be skipped: %v", skipped)
	}
	wantLinked := []string{
		filepath.Join(work, "models", "diffusion_models", filepath.Base(int4DiT)),
		filepath.Join(work, "models", "text_encoders", NVFP4Encoder),
		filepath.Join(work, "models", "vae", filepath.Base(fpVAE)),
	}
	sort.Strings(wantLinked)
	if !reflect.DeepEqual(linked, wantLinked) {
		t.Fatalf("linked = %v\nwant   %v", linked, wantLinked)
	}
	// Forbidden precision-mismatched aliases must not exist.
	for _, forbidden := range []string{
		filepath.Join(work, "models", "vae", VideoVAE),
		filepath.Join(work, "models", "text_encoders", Int4Encoder),
		filepath.Join(work, "models", "diffusion_models", CheckpointRef2VA),
	} {
		if FileExists(forbidden) {
			t.Fatalf("forbidden precision-mismatched link was created: %s", forbidden)
		}
	}
	// ComfyModelsDir must never receive links or files.
	cEntries, _ := os.ReadDir(comfy)
	if len(cEntries) != 1 {
		t.Fatalf("ComfyModelsDir top-level changed: %v", cEntries)
	}
	cvEntries, _ := os.ReadDir(filepath.Join(comfy, "vae"))
	if len(cvEntries) != 0 {
		t.Fatalf("ComfyModelsDir/vae was written into: %v", cvEntries)
	}
	// Idempotent.
	linked2, _ := LinkDiscoveredModels(s, found)
	if len(linked2) != 0 {
		t.Fatalf("second link run linked more files: %v", linked2)
	}
}

func TestCrossVolumeLinkFallsBackToModelPaths(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	volWork := strings.ToUpper(filepath.VolumeName(root))
	var otherVol string
	for c := 'D'; c <= 'Z'; c++ {
		drv := fmt.Sprintf("%c:\\", c)
		if DirExists(drv) && strings.ToUpper(filepath.VolumeName(drv)) != volWork {
			otherVol = drv
			break
		}
	}
	if otherVol == "" {
		t.Skip("only one fixed volume available; cross-volume link test needs 2 drives")
	}
	extDir, err := os.MkdirTemp(otherVol, "tela-xvol-test-*")
	if err != nil {
		t.Skipf("cannot create temp dir on %s: %v", otherVol, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(extDir) })

	// Tiny text stubs on the other volume (never real weights).
	srcTE := filepath.Join(extDir, "qwen3vl_32b_minimax_h3_int4.safetensors")
	srcV := filepath.Join(extDir, "minimax_h3_video_vae_int8_convrot.safetensors")
	srcA := filepath.Join(extDir, "minimax_h3_audio_vae_fp32.safetensors")
	for _, p := range []string{srcTE, srcV, srcA} {
		if err := os.WriteFile(p, []byte("tiny cross-volume stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found := map[string]string{
		ModelKey(srcTE): srcTE,
		ModelKey(srcV):  srcV,
		ModelKey(srcA):  srcA,
	}
	s := Settings{WorkDir: work, ModelPaths: found}
	_, skipped := LinkDiscoveredModels(s, found)
	if len(skipped) == 0 {
		t.Fatalf("cross-volume hardlinks must be skipped (src volume %s, work %s)", otherVol, volWork)
	}
	// Even though hard links failed, ModelPaths + explicit component args resolve everything.
	args, err := BuildComponentArgs(s, ComponentOptions{NeedAudio: true})
	if err != nil {
		t.Fatalf("cross-volume BuildComponentArgs must still succeed via ModelPaths: %v", err)
	}
	assertAbsFile(t, "--text-encoder", argValue(args, "--text-encoder"), srcTE)
	assertAbsFile(t, "--video-vae", argValue(args, "--video-vae"), srcV)
	assertAbsFile(t, "--audio-vae", argValue(args, "--audio-vae"), srcA)
	for _, m := range ModelCatalog(false) {
		if m.Kind == "text_encoders" || m.Kind == "vae" {
			if !ModelPresent(s, m) {
				t.Fatalf("ModelPresent(%s) must be true via cross-volume ModelPaths", m.Name)
			}
		}
	}
}

func TestMergeModelPathsAndResolversDeterministic(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "deep", "a", "b", "c")
	nested2 := filepath.Join(root, "shallow")
	pA := writeScanStub(t, nested, "qwen3vl_32b_minimax_h3_int4.safetensors")
	pC := writeScanStub(t, nested2, NVFP4Encoder) // rank 2 loses to int4
	pL1 := writeScanStub(t, nested, Lora8Step)

	src := map[string]string{
		ModelKey("qwen3vl_32b_minimax_h3_int4.safetensors"): pA,
		ModelKey(NVFP4Encoder):                              pC,
		ModelKey(Lora8Step):                                 pL1,
	}

	wantTE := FindTextEncoder(Settings{ModelPaths: src})
	if wantTE != pA {
		t.Fatalf("int4 TE must win over nvfp4: got %q want %q", wantTE, pA)
	}
	wantMerged := MergeModelPaths(nil, src)

	rng := rand.New(rand.NewSource(42))
	for trial := 0; trial < 50; trial++ {
		// Rebuild map in shuffled insertion order (and different Go map seed per map).
		keys := make([]string, 0, len(src))
		for k := range src {
			keys = append(keys, k)
		}
		rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		shuf := make(map[string]string, len(src))
		for _, k := range keys {
			shuf[k] = src[k]
		}
		s := Settings{ModelPaths: shuf}
		if got := FindTextEncoder(s); got != wantTE {
			t.Fatalf("trial %d FindTextEncoder = %q, want %q", trial, got, wantTE)
		}
		if got := MergeModelPaths(nil, shuf); !reflect.DeepEqual(got, wantMerged) {
			t.Fatalf("trial %d MergeModelPaths = %v, want %v", trial, got, wantMerged)
		}
		if got := ComponentFingerprint(s); got != ComponentFingerprint(Settings{ModelPaths: src}) {
			t.Fatalf("ComponentFingerprint depends on map insertion order: %q", got)
		}
	}
}

func writeSTBinary(t *testing.T, path string, header map[string]any) string {
	t.Helper()
	hb, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	// Pad JSON header with spaces to a multiple of 8 (standard safetensors alignment).
	for len(hb)%8 != 0 {
		hb = append(hb, ' ')
	}
	buf := make([]byte, 8+len(hb)+16)
	binary.LittleEndian.PutUint64(buf[:8], uint64(len(hb)))
	copy(buf[8:], hb)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSafeTensorHeaderPrecisionDetection(t *testing.T) {
	dir := t.TempDir()
	// Neutral filename, FP header -> FP VAE (and no int8 alias).
	fpNeutral := writeSTBinary(t, filepath.Join(dir, "minimax_h3_video_vae_custom.safetensors"), map[string]any{
		"__metadata__":        map[string]string{"format": "pt"},
		"decoder.conv.weight": map[string]any{"dtype": "BF16", "shape": []int{4}, "data_offsets": []int{0, 8}},
	})
	if !videoVAEFP(fpNeutral) || videoVAERank(fpNeutral) != 1 {
		t.Fatal("BF16 header must mark video VAE as FP regardless of filename")
	}
	if got := canonicalAliasFor(fpNeutral, modelKind{subdir: "vae", canonical: VideoVAE}); got != "" {
		t.Fatalf("header-detected FP VAE must not alias to int8 VideoVAE: %q", got)
	}

	// Filename says fp16, but header is I8 -> INT8 wins.
	int8NamedFP := writeSTBinary(t, filepath.Join(dir, "sub", "minimax_h3_video_vae_fp16.safetensors"), map[string]any{
		"__metadata__":   map[string]string{"note": "I8"},
		"encoder.weight": map[string]any{"dtype": "I8", "shape": []int{16}, "data_offsets": []int{0, 16}},
	})
	if videoVAEFP(int8NamedFP) || videoVAERank(int8NamedFP) != 0 {
		t.Fatal("I8 header must win over misleading fp16 filename")
	}

	// DiT with .q_weight suffix in header (neutral filename) -> w4a8; pure I8 pruned DiT -> "".
	ditQW := writeSTBinary(t, filepath.Join(dir, "dit", "minimax_h3_ref2va_pruned_v2.safetensors"), map[string]any{
		"model.layers.0.q_weight": map[string]any{"dtype": "I8", "shape": []int{8}, "data_offsets": []int{0, 8}},
		"model.layers.0.bias":     map[string]any{"dtype": "F16", "shape": []int{8}, "data_offsets": []int{8, 24}},
	})
	if q := ditQuantValue(ditQW); q != "w4a8" {
		t.Fatalf("ditQuantValue with .q_weight = %q, want w4a8", q)
	}
	ditI8 := writeSTBinary(t, filepath.Join(dir, "dit", "minimax_h3_ref2va_pruned_v3.safetensors"), map[string]any{
		"model.layers.0.weight": map[string]any{"dtype": "I8", "shape": []int{8}, "data_offsets": []int{0, 8}},
	})
	if q := ditQuantValue(ditI8); q != "" {
		t.Fatalf("ditQuantValue pure I8 pruned DiT = %q, want empty", q)
	}

	// Corrupt / plain text stub >= 16 bytes -> header parse fails gracefully, filename fallback.
	stub := filepath.Join(dir, "minimax_h3_video_vae_fp16_stub.safetensors")
	if err := os.WriteFile(stub, []byte("this is definitely not a safetensors header at all........"), 0o644); err != nil {
		t.Fatal(err)
	}
	if readSTHeader(stub).ok {
		t.Fatal("plain text must not parse as safetensors header")
	}
	if !videoVAEFP(stub) {
		t.Fatal("unparseable header must fall back to filename fp16 hint")
	}
}
