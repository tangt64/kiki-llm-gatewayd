package control

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Usage contains only counters reported by the model server.
type Usage struct {
	Input  int `json:"prompt_tokens"`
	Output int `json:"completion_tokens"`
}
type profileSample struct {
	Input, Output, InputGuess, Budget int
	Millis, Prediction, Baseline      float64
}
type performanceProfile struct {
	SHA256                               string `json:",omitempty"`
	Model, File, Route, Devices          string
	Context, Count, Loaded, Evaluated    int
	Inputs, Outputs                      int64
	MAE, MAPE, BaselineMAE, BaselineMAPE float64
	Updated                              time.Time
	Last                                 profileSample
	Samples                              []profileSample `json:",omitempty"`
}
type profileStore struct {
	dir     string
	entries map[string]*performanceProfile
	write   sync.Mutex
	saved   map[string]int
	failure string
}
type profileView struct {
	Persistent bool
	Failure    string
	Entries    []performanceProfile
}

func profileID(p *performanceProfile) string {
	fields := []any{p.Model, p.File, p.Context, p.Route, p.Devices}
	if p.SHA256 != "" {
		fields = append(fields, p.SHA256)
	}
	raw, _ := json.Marshal(fields)
	return stateKey(string(raw))
}
func (s *profileStore) open(root string) {
	s.entries = map[string]*performanceProfile{}
	s.saved = map[string]int{}
	if root == "" {
		return
	}
	s.dir = filepath.Join(root, "profiles-v1")
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		s.failure = err.Error()
		return
	}
	files, err := os.ReadDir(s.dir)
	if err != nil {
		s.failure = err.Error()
		return
	}
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		var p performanceProfile
		raw, err := os.ReadFile(filepath.Join(s.dir, file.Name()))
		if err != nil || json.Unmarshal(raw, &p) != nil || file.Name() != profileID(&p)+".json" || len(p.Samples) == 0 || len(p.Samples) > 64 || p.Count < len(p.Samples) {
			s.failure = "일부 프로파일을 읽을 수 없습니다"
			continue
		}
		p.Loaded = p.Count
		key := profileID(&p)
		s.entries[key] = &p
		s.saved[key] = p.Count
	}
}
func (s *profileStore) save(p performanceProfile) {
	if s.dir == "" {
		return
	}
	s.write.Lock()
	defer s.write.Unlock()
	key := profileID(&p)
	if s.saved[key] >= p.Count {
		return
	}
	raw, err := json.Marshal(p)
	if err == nil {
		var tmp *os.File
		tmp, err = os.CreateTemp(s.dir, ".profile-*")
		if err == nil {
			defer os.Remove(tmp.Name())
			_, err = tmp.Write(raw)
			if err == nil {
				err = tmp.Sync()
			}
			closeErr := tmp.Close()
			if err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(tmp.Name(), filepath.Join(s.dir, key+".json"))
			}
		}
	}
	if err != nil {
		s.failure = err.Error()
		return
	}
	s.saved[key] = p.Count
}
func (f *ModelFleet) Profiles() profileView {
	s := &f.profiles
	s.write.Lock()
	out := profileView{Persistent: s.dir != "", Failure: s.failure}
	s.write.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range s.entries {
		v := *p
		v.Samples = nil
		out.Entries = append(out.Entries, v)
	}
	sort.Slice(out.Entries, func(i, j int) bool { return out.Entries[i].Updated.After(out.Entries[j].Updated) })
	return out
}
func (item *fleetModel) profile(status ModelStatus) *performanceProfile {
	s := item.profiles
	if s == nil {
		return nil
	}
	req := item.load.request
	devices := strings.Join(status.Group.Physical, " + ")
	if devices == "" {
		for _, a := range status.Group.Allocations {
			devices += a.HostID + "/" + a.Device + " "
		}
	}
	p := &performanceProfile{SHA256: status.SHA256, Model: req.ID, File: req.File, Context: req.Context, Route: routeName(status), Devices: devices}
	key := profileID(p)
	if old := s.entries[key]; old != nil {
		return old
	}
	return p
}

type prediction struct{ Millis, Input, Output float64 }

func (p *performanceProfile) predict(d demand) prediction {
	if p == nil || len(p.Samples) == 0 {
		return prediction{}
	}
	// Nearby request shapes estimate actual prompt length and output usage.
	var in, out, sum float64
	for i, x := range p.Samples {
		distance := math.Abs(math.Log(float64(d.Input)/float64(max(1, x.InputGuess)))) + math.Abs(math.Log(float64(d.Output)/float64(max(1, x.Budget))))
		weight := math.Pow(.97, float64(len(p.Samples)-1-i)) / math.Pow(1+distance*4, 2)
		in += weight * float64(x.Input) * float64(d.Input) / float64(max(1, x.InputGuess))
		out += weight * min(float64(d.Output), float64(x.Output))
		sum += weight
	}
	in = max(1, in/sum)
	out = max(1, out/sum)
	var ms, weights float64
	for i, x := range p.Samples {
		distance := math.Abs(math.Log(in/float64(max(1, x.Input)))) + math.Abs(math.Log(out/float64(max(1, x.Output))))
		w := math.Pow(.95, float64(len(p.Samples)-1-i)) / math.Pow(1+5*distance, 2)
		// Local scaling accounts for fixed overhead and cheaper prompt tokens.
		ms += w * x.Millis * (1 + in/8 + out) / (1 + float64(x.Input)/8 + float64(x.Output))
		weights += w
	}
	return prediction{ms / weights, in, out}
}
func (s *profileStore) learn(p *performanceProfile, x profileSample) *performanceProfile {
	if p == nil || x.Input <= 0 || x.Output <= 0 || x.Millis <= 0 {
		return nil
	}
	key := profileID(p)
	if old := s.entries[key]; old != nil {
		p = old
	} else {
		s.entries[key] = p
	}
	if x.Prediction > 0 && x.Baseline > 0 {
		p.Evaluated++
		n := float64(p.Evaluated)
		a, b := math.Abs(x.Millis-x.Prediction), math.Abs(x.Millis-x.Baseline)
		p.MAE += (a - p.MAE) / n
		p.MAPE += (100*a/x.Millis - p.MAPE) / n
		p.BaselineMAE += (b - p.BaselineMAE) / n
		p.BaselineMAPE += (100*b/x.Millis - p.BaselineMAPE) / n
	}
	p.Count++
	p.Inputs += int64(x.Input)
	p.Outputs += int64(x.Output)
	p.Last = x
	p.Updated = time.Now()
	p.Samples = append(p.Samples, x)
	if len(p.Samples) > 64 {
		p.Samples = p.Samples[1:]
	}
	snapshot := *p
	snapshot.Samples = append([]profileSample(nil), p.Samples...)
	return &snapshot
}
