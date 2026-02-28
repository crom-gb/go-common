package utility

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jinzhu/copier"
)

// CopyByName copies exported fields from src to dst by matching field names.
// It delegates to github.com/jinzhu/copier which handles method-to-field,
// field-to-method, slice/map propagation and the `copier` struct tag for
// explicit name overrides.
//
// Both src and dst must be pointers to structs (or slices/maps thereof).
//
// Example:
//
//	type A struct{ ID int; Name string }
//	type B struct{ ID int; Name string }
//	err := utility.CopyByName(&b, &a)
func CopyByName(src, dst interface{}) error {
	return copier.Copy(dst, src)
}

// CopyByTag copies fields from src to dst by matching the value of the
// given struct tag key. Fields are matched when both carry the same non-empty,
// non-"-" tag value for the specified key.
//
// Nested structs and pointers to structs are traversed recursively.
// If a source value is not assignable to the destination field type,
// an error is returned.
//
// Example:
//
//	type UserRow struct {
//	    UserID   int    `db:"id"`
//	    FullName string `db:"name"`
//	}
//	type UserDTO struct {
//	    ID   int    `db:"id"`
//	    Name string `db:"name"`
//	}
//	var dto UserDTO
//	err := utility.CopyByTag(&row, &dto, "db")
func CopyByTag(src, dst interface{}, tag string) error {
	srcVal := reflect.ValueOf(src)
	dstVal := reflect.ValueOf(dst)

	// Unwrap pointers.
	for srcVal.Kind() == reflect.Ptr {
		srcVal = srcVal.Elem()
	}
	for dstVal.Kind() == reflect.Ptr {
		dstVal = dstVal.Elem()
	}

	if srcVal.Kind() != reflect.Struct {
		return fmt.Errorf("copier: src must be a struct or pointer to struct, got %s", srcVal.Kind())
	}
	if dstVal.Kind() != reflect.Struct {
		return fmt.Errorf("copier: dst must be a struct or pointer to struct, got %s", dstVal.Kind())
	}
	if !dstVal.CanSet() {
		return fmt.Errorf("copier: dst is not addressable; pass a pointer")
	}

	return copyByTag(srcVal, dstVal, tag)
}

// copyByTag is the recursive helper for CopyWithTag.
func copyByTag(src, dst reflect.Value, tag string) error {
	// Build a tag-value → field-index map for dst.
	dstType := dst.Type()
	dstByTag := make(map[string]int, dstType.NumField())
	for i := 0; i < dstType.NumField(); i++ {
		f := dstType.Field(i)
		if !f.IsExported() {
			continue
		}
		tv := tagName(f.Tag.Get(tag))
		if tv != "" {
			dstByTag[tv] = i
		}
	}

	srcType := src.Type()
	for i := 0; i < srcType.NumField(); i++ {
		sf := srcType.Field(i)
		if !sf.IsExported() {
			continue
		}

		tv := tagName(sf.Tag.Get(tag))
		if tv == "" {
			continue
		}

		di, ok := dstByTag[tv]
		if !ok {
			continue
		}

		srcField := src.Field(i)
		dstField := dst.Field(di)

		if !dstField.CanSet() {
			continue
		}

		// Recurse into nested structs.
		srcElem := derefValue(srcField)
		dstElem := derefValue(dstField)
		if srcElem.IsValid() && srcElem.Kind() == reflect.Struct &&
			dstElem.IsValid() && dstElem.Kind() == reflect.Struct {
			initPointer(dstField)
			if err := copyByTag(srcElem, derefValue(dstField), tag); err != nil {
				return err
			}
			continue
		}

		// Direct assignment — fall back to Convert when types differ.
		if srcField.Type().AssignableTo(dstField.Type()) {
			dstField.Set(srcField)
		} else if srcField.Type().ConvertibleTo(dstField.Type()) {
			dstField.Set(srcField.Convert(dstField.Type()))
		} else {
			return fmt.Errorf("copier: cannot copy field %q (%s) into %q (%s)",
				sf.Name, srcField.Type(), dstType.Field(di).Name, dstField.Type())
		}
	}
	return nil
}

// tagName extracts the primary name from a struct tag value,
// stripping options like ",omitempty" and returning "" for "-".
func tagName(v string) string {
	if v == "" || v == "-" {
		return ""
	}
	name, _, _ := strings.Cut(v, ",")
	return strings.TrimSpace(name)
}

// derefValue dereferences pointer/interface values to the underlying concrete value.
func derefValue(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Ptr || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return reflect.Value{}
		}
		v = v.Elem()
	}
	return v
}

// initPointer ensures a pointer field is non-nil, allocating the pointee when needed.
func initPointer(v reflect.Value) {
	if v.Kind() == reflect.Ptr && v.IsNil() {
		v.Set(reflect.New(v.Type().Elem()))
	}
}
