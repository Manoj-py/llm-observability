package util

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"reflect"
)

type jsonResponse struct {
	Error   bool   `json:"error"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// ReadJsonAndValidate reads a single JSON value from the request body.
func ReadJsonAndValidate(w http.ResponseWriter, r *http.Request, data any) error {
	if err := readJsonFromBody(w, r, data); err != nil {
		return err
	}
	return nil
}

func readJsonFromBody(w http.ResponseWriter, r *http.Request, data any) error {
	maxBytes := 10 << 20 // 10 MB

	r.Body = http.MaxBytesReader(w, r.Body, int64(maxBytes))

	dec := json.NewDecoder(r.Body)
	err := dec.Decode(data)
	if err != nil {
		log.Println(err)
		log.Println(reflect.TypeOf(err))
		return err
	}

	err = dec.Decode(&struct{}{})
	if err != io.EOF {
		return errors.New("body must only have a single JSON value")
	}

	return nil
}

// RebuildRequestBody re-encodes data back onto the request body (used when a
// middleware needs to read then forward the body).
func RebuildRequestBody(r *http.Request, data any) error {
	var requestBodyBuffer bytes.Buffer
	encoder := json.NewEncoder(&requestBodyBuffer)

	if err := encoder.Encode(data); err != nil {
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(requestBodyBuffer.Bytes()))
	r.Header.Set("Content-Type", "application/json")

	return nil
}

// WriteJson writes a JSON response with an optional set of headers.
func WriteJson(w http.ResponseWriter, status int, data any, headers ...http.Header) {
	out, err := json.Marshal(data)
	if err != nil {
		log.Println("unable to marshal json:", err)
	}

	if len(headers) > 0 {
		for key, value := range headers[0] {
			w.Header()[key] = value
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err = w.Write(out); err != nil {
		log.Println("unable to write json:", err)
	}
}

// ErrorJson maps an error to a status code via CustomErrorType (defaulting to
// 400) and writes the standard error envelope.
func ErrorJson(w http.ResponseWriter, err error) {
	var payload jsonResponse
	payload.Error = true
	payload.Message = err.Error()

	statusCode, exists := CustomErrorType[err]
	if exists {
		WriteJson(w, statusCode, payload)
		return
	}
	WriteJson(w, http.StatusBadRequest, payload)
}
