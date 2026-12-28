package control

import "testing"

func TestPersistentTokenProfiles(t *testing.T) {
	dir := t.TempDir()
	var store profileStore
	store.open(dir)
	p := &performanceProfile{Model: "m", File: "m.gguf", Route: "w 36", Devices: "h/cpu", Context: 2048}
	key := profileID(p)
	var snapshot *performanceProfile
	if store.learn(p, profileSample{Millis: 1}) != nil {
		t.Fatal("missing usage counted")
	}
	for i := 0; i < 70; i++ {
		snapshot = store.learn(p, profileSample{Input: 120, Output: 4, Millis: 200, InputGuess: 180, Budget: 64, Prediction: 210, Baseline: 300})
	}
	store.save(*snapshot)
	older := *snapshot
	older.Count = 69
	store.save(older)
	var reload profileStore
	reload.open(dir)
	got := reload.entries[key]
	if got == nil || got.Count != 70 || got.Loaded != 70 || len(got.Samples) != 64 || got.MAE != 10 || got.BaselineMAE != 100 {
		t.Fatal(got)
	}
	v := got.predict(demand{180, 64})
	if v.Millis < 199.99 || v.Millis > 200.01 || v.Output != 4 {
		t.Fatal(v)
	}
	other := *got
	other.Devices = "h/gpu/1"
	if profileID(&other) == key {
		t.Fatal("device collision")
	}
	other = *got
	other.File = "m-q8.gguf"
	if profileID(&other) == key {
		t.Fatal("file collision")
	}
	other = *got
	other.Context = 4096
	if profileID(&other) == key {
		t.Fatal("context collision")
	}
}
