package utility

import (
	"testing"
)

// ---------------------------------------------------------------------------
// Shared fixtures
// ---------------------------------------------------------------------------

type nameA struct {
	ID    int
	Name  string
	Score float64
	Extra string // not present in nameB → should be ignored
}

type nameB struct {
	ID     int
	Name   string
	Score  float64
	Extra2 string // not present in nameA → should stay zero
}

// ---------------------------------------------------------------------------
// CopyByName tests
// ---------------------------------------------------------------------------

func TestCopyByName_BasicFields(t *testing.T) {
	src := nameA{ID: 1, Name: "Alice", Score: 9.5, Extra: "ignored"}
	var dst nameB
	if err := CopyByName(&src, &dst); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.ID != 1 || dst.Name != "Alice" || dst.Score != 9.5 {
		t.Errorf("got %+v", dst)
	}
	if dst.Extra2 != "" {
		t.Errorf("Extra2 should be zero, got %q", dst.Extra2)
	}
}

func TestCopyByName_ZeroValues(t *testing.T) {
	src := nameA{}
	dst := nameB{ID: 99, Name: "existing"}
	if err := CopyByName(&src, &dst); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.ID != 0 || dst.Name != "" {
		t.Errorf("expected zeroed fields, got %+v", dst)
	}
}

func TestCopyByName_SlicePropagation(t *testing.T) {
	srcs := []nameA{{ID: 1, Name: "Alice"}, {ID: 2, Name: "Bob"}}
	var dsts []nameB
	if err := CopyByName(&srcs, &dsts); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(dsts) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(dsts))
	}
	if dsts[0].ID != 1 || dsts[1].Name != "Bob" {
		t.Errorf("got %+v", dsts)
	}
}

func TestCopyByName_SameType(t *testing.T) {
	src := nameA{ID: 42, Name: "Eve", Score: 3.14}
	var dst nameA
	if err := CopyByName(&src, &dst); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst != src {
		t.Errorf("expected identical copy, got %+v", dst)
	}
}

// ---------------------------------------------------------------------------
// CopyByTag tests
// ---------------------------------------------------------------------------

type tagSrc struct {
	UserID   int     `db:"id"`
	FullName string  `db:"name"`
	Score    float32 `db:"score"`
	Ignored  string
	Skip     string `db:"-"`
}

type tagDst struct {
	ID    int     `db:"id"`
	Name  string  `db:"name"`
	Score float64 `db:"score"`
	Other string  `db:"other"`
}

func TestCopyByTag_BasicMapping(t *testing.T) {
	src := tagSrc{UserID: 7, FullName: "Carol", Score: 8.5, Ignored: "x", Skip: "y"}
	var dst tagDst
	if err := CopyByTag(&src, &dst, "db"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.ID != 7 {
		t.Errorf("ID: want 7, got %d", dst.ID)
	}
	if dst.Name != "Carol" {
		t.Errorf("Name: want Carol, got %q", dst.Name)
	}
	if dst.Score < 8.4 || dst.Score > 8.6 {
		t.Errorf("Score: want ~8.5, got %f", dst.Score)
	}
	if dst.Other != "" {
		t.Errorf("Other should stay zero, got %q", dst.Other)
	}
}

func TestCopyByTag_DashTagIgnored(t *testing.T) {
	src := tagSrc{Skip: "should not copy"}
	var dst tagDst
	_ = CopyByTag(&src, &dst, "db")
	if dst.Other != "" {
		t.Errorf("Other should be empty")
	}
}

func TestCopyByTag_OmitemptyOption(t *testing.T) {
	type srcOE struct {
		Val string `json:"value,omitempty"`
	}
	type dstOE struct {
		Val string `json:"value"`
	}
	src := srcOE{Val: "hello"}
	var dst dstOE
	if err := CopyByTag(&src, &dst, "json"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Val != "hello" {
		t.Errorf("want hello, got %q", dst.Val)
	}
}

func TestCopyByTag_NestedStruct(t *testing.T) {
	type inner struct {
		City string `loc:"city"`
	}
	type srcNested struct {
		Name    string `loc:"name"`
		Address inner  `loc:"addr"`
	}
	type dstInner struct {
		City string `loc:"city"`
	}
	type dstNested struct {
		Name    string   `loc:"name"`
		Address dstInner `loc:"addr"`
	}

	src := srcNested{Name: "Dave", Address: inner{City: "Berlin"}}
	var dst dstNested
	if err := CopyByTag(&src, &dst, "loc"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Name != "Dave" {
		t.Errorf("Name: want Dave, got %q", dst.Name)
	}
	if dst.Address.City != "Berlin" {
		t.Errorf("City: want Berlin, got %q", dst.Address.City)
	}
}

func TestCopyByTag_PointerNestedStruct(t *testing.T) {
	type inner struct {
		Val int `x:"val"`
	}
	type srcP struct {
		Child *inner `x:"child"`
	}
	type dstInner struct {
		Val int `x:"val"`
	}
	type dstP struct {
		Child *dstInner `x:"child"`
	}

	src := srcP{Child: &inner{Val: 42}}
	var dst dstP
	if err := CopyByTag(&src, &dst, "x"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Child == nil {
		t.Fatal("expected dst.Child to be allocated")
	}
	if dst.Child.Val != 42 {
		t.Errorf("Val: want 42, got %d", dst.Child.Val)
	}
}

func TestCopyByTag_NilNestedPointer(t *testing.T) {
	type inner struct {
		Val int `x:"val"`
	}
	type srcP struct {
		Child *inner `x:"child"`
	}
	type dstInner struct {
		Val int `x:"val"`
	}
	type dstP struct {
		Child *dstInner `x:"child"`
	}

	src := srcP{Child: nil}
	var dst dstP
	if err := CopyByTag(&src, &dst, "x"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Child != nil {
		t.Errorf("expected dst.Child to remain nil")
	}
}

func TestCopyByTag_NoMatchingTag(t *testing.T) {
	type srcNoTag struct{ Name string }
	type dstNoTag struct{ Name string }

	src := srcNoTag{Name: "Frank"}
	var dst dstNoTag
	if err := CopyByTag(&src, &dst, "db"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Name != "" {
		t.Errorf("expected empty Name, got %q", dst.Name)
	}
}

func TestCopyByTag_InvalidSrc(t *testing.T) {
	var dst tagDst
	err := CopyByTag("not a struct", &dst, "db")
	if err == nil {
		t.Fatal("expected error for non-struct src")
	}
}

func TestCopyByTag_InvalidDst(t *testing.T) {
	src := tagSrc{UserID: 1}
	err := CopyByTag(&src, "not a struct", "db")
	if err == nil {
		t.Fatal("expected error for non-struct dst")
	}
}

func TestCopyByTag_NonAddressableDst(t *testing.T) {
	src := tagSrc{UserID: 1}
	var dst tagDst
	err := CopyByTag(&src, dst, "db")
	if err == nil {
		t.Fatal("expected error for non-addressable dst")
	}
}

func TestCopyByTag_FourLevelNested(t *testing.T) {
	type srcL4 struct {
		Code string `q:"code"`
	}
	type srcL3 struct {
		Label string `q:"label"`
		L4    srcL4  `q:"l4"`
	}
	type srcL2 struct {
		Title string `q:"title"`
		L3    srcL3  `q:"l3"`
	}
	type srcL1 struct {
		Name string `q:"name"`
		L2   srcL2  `q:"l2"`
	}

	type dstL4 struct {
		Code string `q:"code"`
	}
	type dstL3 struct {
		Label string `q:"label"`
		L4    dstL4  `q:"l4"`
	}
	type dstL2 struct {
		Title string `q:"title"`
		L3    dstL3  `q:"l3"`
	}
	type dstL1 struct {
		Name string `q:"name"`
		L2   dstL2  `q:"l2"`
	}

	src := srcL1{
		Name: "L1",
		L2: srcL2{
			Title: "L2",
			L3: srcL3{
				Label: "L3",
				L4:    srcL4{Code: "L4"},
			},
		},
	}
	var dst dstL1
	if err := CopyByTag(&src, &dst, "q"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dst.Name != "L1" {
		t.Errorf("L1 Name: want L1, got %q", dst.Name)
	}
	if dst.L2.Title != "L2" {
		t.Errorf("L2 Title: want L2, got %q", dst.L2.Title)
	}
	if dst.L2.L3.Label != "L3" {
		t.Errorf("L3 Label: want L3, got %q", dst.L2.L3.Label)
	}
	if dst.L2.L3.L4.Code != "L4" {
		t.Errorf("L4 Code: want L4, got %q", dst.L2.L3.L4.Code)
	}
}
