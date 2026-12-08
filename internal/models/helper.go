package models

import "reflect"

func Columns(m any) []string {
	t := reflect.TypeOf(m)

	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	var cols []string
	for i := range t.NumField() {
		field := t.Field(i)

		if field.Anonymous {
			cols = append(cols, Columns(reflect.New(field.Type).Elem().Interface())...)
			continue
		}

		tag := field.Tag.Get("db")
		if tag == "" {
			continue
		}
		cols = append(cols, tag)
	}

	return cols
}
