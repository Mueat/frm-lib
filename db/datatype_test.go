package db

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDataTypeJson(t *testing.T) {
	j := DataTypeJson{RawMessage: json.RawMessage(`{"a":1}`)}
	v, err := j.Value()
	if err != nil {
		t.Fatalf("Value error: %v", err)
	}
	if v != `{"a":1}` {
		t.Fatalf("Value = %#v, want json text", v)
	}

	var empty DataTypeJson
	v, err = empty.Value()
	if err != nil || v != nil {
		t.Fatalf("empty Value = %#v, %v; want nil, nil", v, err)
	}

	var scanned DataTypeJson
	if err := scanned.Scan(nil); err != nil {
		t.Fatalf("Scan(nil) error: %v", err)
	}
	if !scanned.IsEmpty() {
		t.Fatalf("Scan(nil) should be empty")
	}
	if err := scanned.Scan([]byte(`{"b":2}`)); err != nil {
		t.Fatalf("Scan json error: %v", err)
	}
	if scanned.String() != `{"b":2}` {
		t.Fatalf("Scan json = %q", scanned.String())
	}
	if err := scanned.Scan(`not-json`); err == nil {
		t.Fatalf("Scan invalid json should fail")
	}
	if err := scanned.Scan(123); err == nil {
		t.Fatalf("Scan int should fail")
	}

	b, err := json.Marshal(DataTypeJson{RawMessage: json.RawMessage(`{"a":1}`)})
	if err != nil || string(b) != `{"a":1}` {
		t.Fatalf("MarshalJSON = %s, %v", b, err)
	}
	b, err = json.Marshal(DataTypeJson{})
	if err != nil || string(b) != "null" {
		t.Fatalf("empty MarshalJSON = %s, %v", b, err)
	}

	var restored DataTypeJson
	if err := json.Unmarshal([]byte(`{"c":3}`), &restored); err != nil {
		t.Fatalf("UnmarshalJSON error: %v", err)
	}
	if restored.String() != `{"c":3}` {
		t.Fatalf("UnmarshalJSON = %q", restored.String())
	}
	if err := json.Unmarshal([]byte(`null`), &restored); err != nil || !restored.IsEmpty() {
		t.Fatalf("UnmarshalJSON null = %v, empty=%v", err, restored.IsEmpty())
	}
	if err := json.Unmarshal([]byte(`{bad`), &restored); err == nil {
		t.Fatalf("UnmarshalJSON invalid should fail")
	}

	j = DataTypeJson{RawMessage: json.RawMessage(`{"a":1}`)}
	var out struct{ A int }
	if err := j.UnmarshalTo(&out); err != nil || out.A != 1 {
		t.Fatalf("UnmarshalTo out=%+v err=%v", out, err)
	}
	if err := (&DataTypeJson{}).UnmarshalTo(&out); err == nil {
		t.Fatalf("UnmarshalTo empty should fail")
	}
}

func TestDataTypeNumbers(t *testing.T) {
	n := DataTypeNumbers{V: []int64{1, 2, 3}}
	v, err := n.Value()
	if err != nil || v != "1,2,3" {
		t.Fatalf("Value = %#v, %v", v, err)
	}
	var empty DataTypeNumbers
	v, err = empty.Value()
	if err != nil || v != nil {
		t.Fatalf("empty Value = %#v, %v; want nil", v, err)
	}

	var scanned DataTypeNumbers
	if err := scanned.Scan(nil); err != nil || len(scanned.V) != 0 {
		t.Fatalf("Scan(nil) = %v, %v", scanned.V, err)
	}
	if err := scanned.Scan("1,2,3"); err != nil || len(scanned.V) != 3 || scanned.V[2] != 3 {
		t.Fatalf("Scan comma = %v, %v", scanned.V, err)
	}
	if err := scanned.Scan([]byte(`[4,5,6]`)); err != nil || len(scanned.V) != 3 || scanned.V[0] != 4 || scanned.V[2] != 6 {
		t.Fatalf("Scan json = %v, %v", scanned.V, err)
	}
	if err := scanned.Scan("1,x,3"); err == nil {
		t.Fatalf("Scan invalid element should fail")
	}
	if err := scanned.Scan(""); err != nil || len(scanned.V) != 0 {
		t.Fatalf("Scan empty = %v, %v", scanned.V, err)
	}

	b, err := json.Marshal(DataTypeNumbers{V: []int64{7, 8}})
	if err != nil || string(b) != "[7,8]" {
		t.Fatalf("MarshalJSON = %s, %v", b, err)
	}
	b, err = json.Marshal(DataTypeNumbers{})
	if err != nil || string(b) != "null" {
		t.Fatalf("empty MarshalJSON = %s, %v", b, err)
	}
	var restored DataTypeNumbers
	if err := json.Unmarshal([]byte(`[9,10]`), &restored); err != nil || len(restored.V) != 2 || restored.V[1] != 10 {
		t.Fatalf("UnmarshalJSON = %v, %v", restored.V, err)
	}
	if err := json.Unmarshal([]byte(`null`), &restored); err != nil || restored.V != nil {
		t.Fatalf("UnmarshalJSON null = %v, %v", restored.V, err)
	}
}

func TestDataTypeDate(t *testing.T) {
	// UnmarshalJSON 不应再因 nil *time.Time 而 panic。
	var d DataTypeDate
	if err := json.Unmarshal([]byte(`"2022-01-02"`), &d); err != nil {
		t.Fatalf("UnmarshalJSON error: %v", err)
	}
	if d.Time == nil || d.Time.Format("2006-01-02") != "2022-01-02" {
		t.Fatalf("UnmarshalJSON got %v", d.Time)
	}
	b, err := json.Marshal(d)
	if err != nil || string(b) != `"2022-01-02"` {
		t.Fatalf("MarshalJSON = %s, %v", b, err)
	}
	if err := json.Unmarshal([]byte(`null`), &d); err != nil || d.Time != nil {
		t.Fatalf("UnmarshalJSON null = %v, %v", d.Time, err)
	}
	if err := json.Unmarshal([]byte(`""`), &d); err != nil || d.Time != nil {
		t.Fatalf("UnmarshalJSON empty = %v, %v", d.Time, err)
	}
	if err := json.Unmarshal([]byte(`"not-a-date"`), &d); err == nil {
		t.Fatalf("UnmarshalJSON invalid should fail")
	}

	now := time.Date(2022, 3, 4, 5, 6, 7, 0, time.Local)
	if err := d.Scan(now); err != nil || d.Time == nil || !d.Time.Equal(now) {
		t.Fatalf("Scan time.Time = %v, %v", d.Time, err)
	}
	if err := d.Scan("2022-04-05"); err != nil || d.Time == nil || d.Time.Format("2006-01-02") != "2022-04-05" {
		t.Fatalf("Scan string = %v, %v", d.Time, err)
	}
	if err := d.Scan([]byte("2022-05-06")); err != nil || d.Time == nil || d.Time.Format("2006-01-02") != "2022-05-06" {
		t.Fatalf("Scan bytes = %v, %v", d.Time, err)
	}
	if err := d.Scan(nil); err != nil || d.Time != nil {
		t.Fatalf("Scan nil = %v, %v", d.Time, err)
	}
	if err := d.Scan(123); err == nil {
		t.Fatalf("Scan int should fail")
	}
	v, err := d.Value()
	if err != nil || v != nil {
		t.Fatalf("Value empty = %v, %v", v, err)
	}
	v, err = (DataTypeDate{Time: &now}).Value()
	if err != nil || v == nil {
		t.Fatalf("Value = %v, %v", v, err)
	}
	// zero time marshals to null
	zero := time.Time{}
	b, _ = json.Marshal(DataTypeDate{Time: &zero})
	if string(b) != "null" {
		t.Fatalf("zero date MarshalJSON = %s", b)
	}
}

func TestDataTypeDateStamp(t *testing.T) {
	var d DataTypeDateStamp
	if err := json.Unmarshal([]byte(`"2022-01-02 10:20:30"`), &d); err != nil {
		t.Fatalf("UnmarshalJSON error: %v", err)
	}
	if d.Time == nil || d.Time.Format("2006-01-02 15:04:05") != "2022-01-02 10:20:30" {
		t.Fatalf("UnmarshalJSON got %v", d.Time)
	}
	b, err := json.Marshal(d)
	if err != nil || string(b) != `"2022-01-02 10:20:30"` {
		t.Fatalf("MarshalJSON = %s, %v", b, err)
	}
	if err := json.Unmarshal([]byte(`null`), &d); err != nil || d.Time != nil {
		t.Fatalf("UnmarshalJSON null = %v, %v", d.Time, err)
	}
	if err := json.Unmarshal([]byte(`"2022-01-02T10:20:30+08:00"`), &d); err != nil || d.Time == nil {
		t.Fatalf("UnmarshalJSON rfc3339 = %v, %v", d.Time, err)
	}
	if err := d.Scan("2022-06-07 08:09:10"); err != nil || d.Time == nil || d.Time.Format("2006-01-02 15:04:05") != "2022-06-07 08:09:10" {
		t.Fatalf("Scan = %v, %v", d.Time, err)
	}
	if err := d.Scan(nil); err != nil || d.Time != nil {
		t.Fatalf("Scan nil = %v, %v", d.Time, err)
	}
	if err := d.Scan(1.5); err == nil {
		t.Fatalf("Scan float should fail")
	}
}
