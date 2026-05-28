package environment

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// LoadEnv populates a pointer-to-struct from environment variables using `env`
// struct tags. It loads a .env file if present (searching a few parent dirs so
// it works from the repo root, the backend dir, or a test package dir).
//
// Difference from a strict loader: unset variables are skipped (with the field
// left at its zero value) rather than aborting. This is deliberate for a
// multi-binary repo where, say, the worker has no provider keys set. Missing
// *required* values surface as downstream errors (e.g. the Postgres connector
// failing to dial), which is clearer than a generic "missing env" abort.
func (e EnvironmentStruct) LoadEnv(config any) error {
	godotenv.Load("./.env")
	godotenv.Load("../.env")
	godotenv.Load("../../.env")

	value := reflect.ValueOf(config)
	if value.Kind() != reflect.Ptr || value.Elem().Kind() != reflect.Struct {
		return errors.New("config must be a pointer to a struct")
	}

	value = value.Elem()
	valueType := value.Type()

	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		fieldType := valueType.Field(i)
		envTag := fieldType.Tag.Get("env")

		if envTag == "" {
			continue
		}

		envValue, ok := os.LookupEnv(envTag)
		if !ok {
			// Skip unset variables; leave the field at its zero value.
			continue
		}

		if !field.CanSet() {
			return errors.New("cannot set field value: " + fieldType.Name)
		}

		switch field.Type().Kind() {
		case reflect.String:
			field.SetString(envValue)

		case reflect.Slice:
			if fieldType.Type.Elem().Kind() != reflect.String {
				return errors.New("slice elements must be of type strings")
			}
			envValues := strings.Split(envValue, ",")
			field.Set(reflect.ValueOf(envValues))

		case reflect.Int64:
			switch field.Type().String() {
			case "time.Duration":
				dur, err := time.ParseDuration(envValue)
				if err != nil {
					return err
				}
				field.Set(reflect.ValueOf(dur))
			}
		}
	}

	return nil
}
