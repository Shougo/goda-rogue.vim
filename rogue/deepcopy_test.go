package rogue

import (
	"reflect"
	"sync"
)

// The built-in dungeon, loaded once for the tests: cave returns a copy of
// it, which a test may change. (Loading it for every test was a third of
// the time of the tests.)
var (
	caveOnce sync.Once
	caveDef  *Dungeon
	caveErr  error
)

// deepCopy returns a copy of v that shares nothing with it that a test
// could change: pointers, slices and maps are copied, the same pointer
// to the same copy. The unexported fields of a struct are copied as they
// are (Dungeon's indexes: index makes them again).
func deepCopy[T any](v T) T {
	seen := map[uintptr]reflect.Value{}
	return copyValue(reflect.ValueOf(v), seen).Interface().(T)
}

func copyValue(v reflect.Value, seen map[uintptr]reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		if c, ok := seen[v.Pointer()]; ok {
			return c
		}
		c := reflect.New(v.Type().Elem())
		seen[v.Pointer()] = c
		c.Elem().Set(copyValue(v.Elem(), seen))
		return c
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			c.Index(i).Set(copyValue(v.Index(i), seen))
		}
		return c
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		c := reflect.MakeMapWithSize(v.Type(), v.Len())
		for it := v.MapRange(); it.Next(); {
			c.SetMapIndex(it.Key(), copyValue(it.Value(), seen))
		}
		return c
	case reflect.Struct:
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				c.Field(i).Set(copyValue(v.Field(i), seen))
			}
		}
		return c
	case reflect.Array:
		c := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			c.Index(i).Set(copyValue(v.Index(i), seen))
		}
		return c
	}
	return v
}
