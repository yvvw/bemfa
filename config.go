package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"bemfa/internal/action"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const defaultServer = "ssl://bemfa.com:9503"

//go:embed config.schema.json
var schemaJSON []byte

var configSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	const name = "https://raw.githubusercontent.com/yvvw/bemfa/main/config.schema.json"
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name, doc); err != nil {
		return nil, err
	}
	return c.Compile(name)
})

type config struct {
	MQTT struct {
		Server         string          `json:"server"`
		Token          string          `json:"token"`
		ConnectTimeout action.Duration `json:"connect_timeout"`
		OpTimeout      action.Duration `json:"op_timeout"`
	} `json:"mqtt"`
	Rules       []action.Rule `json:"rules"`
	Unsubscribe struct {
		Topics []string `json:"topics"`
		Times  uint     `json:"times"`
	} `json:"unsubscribe"`
}

func loadConfig(path string) (*config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	schema, err := configSchema()
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := schema.Validate(doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var c config
	c.MQTT.Server = defaultServer
	c.MQTT.ConnectTimeout = action.Duration(5 * time.Second)
	c.MQTT.OpTimeout = action.Duration(5 * time.Second)
	c.Unsubscribe.Times = 1
	// Decode the validated object so duplicate keys cannot merge extra fields.
	validated, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(validated, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if token, ok := os.LookupEnv("BEMFA_TOKEN"); ok {
		c.MQTT.Token = token
	}
	if strings.TrimSpace(c.MQTT.Token) == "" {
		return nil, errors.New("set BEMFA_TOKEN or mqtt.token")
	}
	for _, topic := range c.Unsubscribe.Topics {
		if len(topic) > 65535 {
			return nil, errors.New("unsubscribe topic exceeds MQTT length limit")
		}
	}
	return &c, nil
}
