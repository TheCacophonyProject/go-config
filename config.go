// go-config - Library for reading cacophony config files.
// Copyright (C) 2018, The Cacophony Project
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <http://www.gnu.org/licenses/>.

package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/TheCacophonyProject/event-reporter/v3/eventclient"
	"github.com/gofrs/flock"
	"github.com/mitchellh/mapstructure"
	"github.com/spf13/afero"
	"github.com/spf13/cast"
	"github.com/spf13/viper"

	toml "github.com/pelletier/go-toml"
)

type ConfigArgs struct {
	ConfigDir string `arg:"--config-dir" default:"/etc/cacophony/" help:"path to configuration directory"`
}

type Config struct {
	v         *viper.Viper
	fileLock  *flock.Flock
	AutoWrite bool
	mu        sync.Mutex
	// unwritten is true when changes have been set in memory but not yet written to the
	// file. update() leaves the in-memory settings alone until write() or Reload()
	// clears it.
	unwritten bool
}

const (
	DefaultConfigDir = "/etc/cacophony"
	ConfigFileName   = "config.toml"
	lockRetryDelay   = 678 * time.Millisecond
	TimeFormat       = time.RFC3339
)

type section struct {
	key          string
	mapToStruct  func(map[string]interface{}) (interface{}, error)
	validate     func(interface{}) error
	defaultValue func() interface{}
	pointerValue func() interface{}
}

var (
	allSections               = map[string]section{} // each different section file has an init function that will add to this.
	allSectionDecodeHookFuncs = []mapstructure.DecodeHookFunc{}
	writeEvents               = true // This can be set to false for testing.
)

// Helpers for testing purposes
var (
	fs           = afero.NewOsFs()
	now          = time.Now
	lockFilePath = func(configFile string) string {
		return configFile + ".lock"
	}
)
var (
	lockTimeout         = 10 * time.Second
	mapStrInterfaceType = reflect.TypeOf(map[string]interface{}{})
)

func GetDefaults() map[string]interface{} {
	configDefaults := make(map[string]interface{})
	for key, section := range allSections {
		if key == SecretsKey {
			continue // Skip secrets
		}
		configDefaults[key] = section.defaultValue()
	}
	return configDefaults
}

func GetAllSections() map[string]interface{} {
	configValues := make(map[string]interface{})
	for key, section := range allSections {
		if key == SecretsKey {
			continue // Skip secrets
		}
		configValues[key] = section.pointerValue()
	}

	return configValues
}

func (c *Config) GetAllValues() (map[string]interface{}, error) {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	configValues := GetAllSections()

	for section, sectionStruct := range configValues {
		if sectionStruct == nil {
			continue
		}
		err := c.unmarshal(section, sectionStruct)
		if err != nil {
			return nil, err
		}
	}

	return configValues, nil
}

// New created a new config and loads files from the given directory
func New(dir string) (*Config, error) {
	// TODO Take service name and restart service if config changes
	configFile := path.Join(dir, ConfigFileName)
	c := &Config{
		v:         viper.New(),
		fileLock:  flock.New(lockFilePath(configFile)),
		AutoWrite: true,
	}
	c.v.SetFs(fs)
	c.v.SetConfigFile(configFile)
	if err := c.readInConfig(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) ReadInConfig() error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	return c.readInConfig()
}

func (c *Config) readInConfig() error {
	if err := c.getFileLock(); err != nil {
		return err
	}
	defer c.fileLock.Unlock()
	return c.v.ReadInConfig()
}

func (c *Config) Unmarshal(key string, raw interface{}) error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	return c.unmarshal(key, raw)
}

func (c *Config) unmarshal(key string, raw interface{}) error {
	return c.v.UnmarshalKey(key, raw)
}

// Set can only update one section at a time.
func (c *Config) Set(key string, value interface{}) error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	if err := c.set(key, value); err != nil {
		return err
	}

	// If should, write config
	if c.AutoWrite {
		return c.write()
	}
	return nil
}

// Set can only update one section at a time.
func (c *Config) set(key string, value interface{}) error {
	if !checkIfSectionKey(key) {
		return notSectionKeyError(key)
	}
	if err := c.update(); err != nil {
		return err
	}
	return c.setSection(key, value)
}

// setSection sets a section without re-reading the config file first.
func (c *Config) setSection(key string, value interface{}) error {
	kind := reflect.ValueOf(value).Kind()
	if kind == reflect.Struct || kind == reflect.Ptr {
		return c.setStruct(key, value)
	}
	if err := c.validateAndSet(key, value); err != nil {
		return err
	}
	return nil
}

// SetFromMap can only update one section at a time.
func (c *Config) SetFromMap(sectionKey string, newConfig map[string]interface{}, force bool) error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	if err := c.setFromMap(sectionKey, newConfig, force); err != nil {
		return err
	}

	// If should, write config
	if c.AutoWrite {
		return c.write()
	}
	return nil
}

func (c *Config) setFromMap(sectionKey string, newConfig map[string]interface{}, force bool) error {
	if !checkIfSectionKey(sectionKey) {
		return notSectionKeyError(sectionKey)
	}
	if err := c.update(); err != nil {
		return err
	}

	// Convert to section for type conversion and other checks
	section := allSections[sectionKey]
	newStruct, err := section.mapToStruct(newConfig)
	if err != nil {
		if force {
			// If failed to convert new config map to a struct of that section then
			// try writing to section with a map instead.
			return c.set(sectionKey, newConfig)
		}
		return err
	}

	// Pull out parts from section for writing to config as to not write zero values
	newMap, err := interfaceToMap(newStruct)
	if err != nil {
		return err
	}
	newMap = copyAndInsensitiviseMap(newMap)
	for key := range newConfig {
		val, ok := newMap[strings.ToLower(key)]
		if !ok {
			return fmt.Errorf("could not find key '%s' in map", key)
		}
		newConfig[key] = val
	}
	return c.set(sectionKey, newConfig)
}

func (c *Config) SetField(sectionKey, valueKey, value string, force bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !checkIfSectionKey(sectionKey) {
		return notSectionKeyError(sectionKey)
	}

	section := allSections[sectionKey]
	s := map[string]interface{}{}
	c.unmarshal(section.key, &s)
	s[valueKey] = value
	delete(s, "updated")
	return c.setFromMap(sectionKey, s, force)
}

func (c *Config) Update() error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	return c.update()
}

// update re-reads the config file so that changes made by other processes are seen.
// It does nothing while there are changes that have been set but not yet written
// (AutoWrite is off): re-reading would replace them with what is on disk, so only the
// last of several sets made before a Write would survive.
func (c *Config) update() error {
	if c.unwritten {
		return nil
	}
	return c.readInConfig()
}

func (c *Config) Reload() error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	configFile := c.v.ConfigFileUsed()
	// Need a new viper instance to clear old settings
	c.v = viper.New()
	c.v.SetFs(fs)
	c.v.SetConfigFile(configFile)
	c.unwritten = false
	return c.readInConfig()
}

// TODO Only update if given time is after the "udpate" field of the section updating and set "update" field to given time if updating
/*
func (c *Config) StrictSet(key string, value interface{}, time time.Time) error {
	return nil
}
*/

func (c *Config) Unset(key string) error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	if err := c.unset(key); err != nil {
		return err
	}

	// If should, write config
	if c.AutoWrite {
		return c.write()
	}
	return nil
}

func (c *Config) unset(key string) error {
	configMap := c.v.AllSettings()
	path := strings.Split(key, ".")
	deepestMap, err := deepSearch(configMap, path[0:len(path)-1])
	if err != nil {
		return err
	}
	delete(deepestMap, path[len(path)-1])
	configTOML, err := encodeTOML(configMap)
	if err != nil {
		return err
	}
	configFile := c.v.ConfigFileUsed()
	// Need a new viper instance to clear old settings
	c.v = viper.New()
	c.v.SetFs(fs)
	c.v.SetConfigFile(configFile)
	if err := c.v.ReadConfig(bytes.NewReader(configTOML)); err != nil {
		return err
	}
	c.v.Set(path[0]+".updated", now())
	c.unwritten = true
	return nil
}

var errNoFileLock = errors.New("failed to get lock on file")

func (c *Config) getFileLock() error {
	lockCtx, cancel := context.WithTimeout(context.Background(), lockTimeout)
	defer cancel()
	locked, err := c.fileLock.TryLockContext(lockCtx, lockRetryDelay)
	if err != nil {
		return err
	} else if !locked {
		return errNoFileLock
	}
	return nil
}

func interfaceToMap(value interface{}) (m map[string]interface{}, err error) {
	decodeHookFuncs := mapstructure.ComposeDecodeHookFunc(allSectionDecodeHookFuncs...)
	decoderConfig := mapstructure.DecoderConfig{
		DecodeHook: decodeHookFuncs,
		Result:     &m,
	}
	decoder, err := mapstructure.NewDecoder(&decoderConfig)
	if err != nil {
		return nil, err
	}
	err = decoder.Decode(value)
	return
}

func (c *Config) setStruct(key string, value interface{}) error {
	m, err := interfaceToMap(value)
	if err != nil {
		return err
	}
	if err := c.validateAndSet(key, m); err != nil {
		return err
	}
	return nil
}

func (c *Config) Write() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.write()
}

func (c *Config) write() error {
	configMap := map[string]interface{}{}
	for key := range allSections {
		if key != SecretsKey {
			configMap[key] = c.get(key)
		}
	}

	if writeEvents {
		event := eventclient.Event{
			Timestamp: time.Now(),
			Type:      "config",
			Details:   configMap,
		}
		eventclient.AddEvent(event)
		eventclient.UploadEvents()

	}
	if err := c.getFileLock(); err != nil {
		return err
	}
	defer c.fileLock.Unlock()
	if err := c.writeConfigFile(); err != nil {
		return err
	}
	c.unwritten = false
	return nil
}

// writeConfigFile writes the config file as viper does, but keeping fractions of a
// second in times.
func (c *Config) writeConfigFile() error {
	configTOML, err := encodeTOML(c.v.AllSettings())
	if err != nil {
		return err
	}
	f, err := fs.OpenFile(c.v.ConfigFileUsed(), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(configTOML); err != nil {
		return err
	}
	return f.Sync()
}

// encodeTOML encodes settings as TOML, as viper does, but with times to the
// nanosecond. go-toml writes them to the second, so a section changed twice in a
// second, as can happen when a sync takes settings and they are then changed on the
// device, would be marked as updated at the same time both times.
func encodeTOML(settings map[string]any) ([]byte, error) {
	tree, err := toml.TreeFromMap(settings)
	if err != nil {
		return nil, err
	}
	keepTimeFractions(tree)
	configTOML, err := tree.ToTomlString()
	return []byte(configTOML), err
}

// keepTimeFractions replaces the times in tree with TOML date-times to the
// nanosecond, which go-toml writes as they are.
func keepTimeFractions(tree *toml.Tree) {
	for _, key := range tree.Keys() {
		switch value := tree.GetPath([]string{key}).(type) {
		case *toml.Tree:
			keepTimeFractions(value)
		case []*toml.Tree:
			for _, subtree := range value {
				keepTimeFractions(subtree)
			}
		case time.Time:
			tree.SetPath([]string{key}, []byte(value.Format(time.RFC3339Nano)))
		}
	}
}

func notSectionKeyError(key string) error {
	return fmt.Errorf("'%s' is not a key for a section", key)
}

func checkIfSectionKey(key string) bool {
	_, ok := allSections[key]
	return ok
}

func (c *Config) validateAndSet(key string, value interface{}) error {
	// Section will be the first part of the key
	section := strings.Split(key, ".")[0]
	// Validate the section first.
	if err := allSections[section].validate(value); err != nil {
		return err
	}

	// if value is a map then remove all the keys in it
	if m, ok := value.(map[string]interface{}); ok {
		for k := range m {
			c.unset(key + "." + k)
		}
	}

	c.v.Set(key, value)
	c.v.Set(section+".updated", now())
	c.unwritten = true
	return nil
}

func (c *Config) Get(key string) interface{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.v.Get(key)
}

func (c *Config) SetMultipleSections(newConfig map[string]interface{}) error {
	// Get mutex lock
	c.mu.Lock()
	defer c.mu.Unlock()

	// Run actual target function
	if err := c.setMultipleSections(newConfig); err != nil {
		return err
	}

	// If should, write config
	if c.AutoWrite {
		return c.write()
	}
	return nil
}

func (c *Config) setMultipleSections(newConfig map[string]interface{}) error {
	// Validate all sections before setting them.
	for sectionKey, value := range newConfig {
		section, ok := allSections[sectionKey]
		if !ok {
			return notSectionKeyError(sectionKey)
		}
		if err := section.validate(value); err != nil {
			return err
		}
	}

	// Read the config once before setting the sections. Calling set for each
	// section would re-read the config file every time, losing sections set
	// before it that haven't been written yet.
	if err := c.update(); err != nil {
		return err
	}
	for key, value := range newConfig {
		if err := c.setSection(key, value); err != nil {
			return fmt.Errorf("only partial config set, failed to set %s: %v", key, err)
		}
	}

	return nil
}

func (c *Config) get(key string) interface{} {
	return c.v.Get(key)
}

func SetFs(f afero.Fs) {
	fs = f
}

func SetLockFilePath(f func(string) string) {
	lockFilePath = f
}

func decodeStructFromMap(s interface{}, m map[string]interface{}, decodeHook interface{}) error {
	decoderConfig := mapstructure.DecoderConfig{
		DecodeHook:       mapstructure.ComposeDecodeHookFunc(stringToDuration, stringToTime),
		Result:           s,
		WeaklyTypedInput: true,
		ErrorUnused:      true,
	}
	if decodeHook != nil {
		decoderConfig.DecodeHook = mapstructure.ComposeDecodeHookFunc(decodeHook, decoderConfig.DecodeHook)
	}
	decoder, err := mapstructure.NewDecoder(&decoderConfig)
	if err != nil {
		return err
	}
	return decoder.Decode(m)
}

func stringToDuration(f reflect.Type, t reflect.Type, data interface{}) (interface{}, error) {
	if t != reflect.TypeOf(time.Second) || f.Kind() != reflect.String {
		return data, nil
	}
	return time.ParseDuration(data.(string))
}

func stringToTime(f reflect.Type, t reflect.Type, data interface{}) (interface{}, error) {
	if t != reflect.TypeOf(time.Time{}) || f.Kind() != reflect.String {
		return data, nil
	}
	return time.Parse(TimeFormat, data.(string))
}

// Slightly edited from viper library: https://github.com/spf13/viper/blob/master/util.go#L199
// deepSearch scans deep maps, following the key indexes listed in the
// sequence "path".
// The last value is expected to be another map, and is returned.
//
// In case intermediate keys do not exist, or map to a non-map value, an error is returned
func deepSearch(m map[string]interface{}, path []string) (map[string]interface{}, error) {
	for _, k := range path {
		m2, ok := m[k]
		if !ok {
			return m, errors.New("error with following path in map")
		}
		m3, ok := m2.(map[string]interface{})
		if !ok {
			return m, errors.New("error with following path in map")
		}
		m = m3
	}
	return m, nil
}

// From viper library: https://github.com/spf13/viper/blob/master/util.go#L51
// copyAndInsensitiviseMap behaves like insensitiviseMap, but creates a copy of
// any map it makes case insensitive.
func copyAndInsensitiviseMap(m map[string]interface{}) map[string]interface{} {
	nm := make(map[string]interface{})

	for key, val := range m {
		lkey := strings.ToLower(key)
		switch v := val.(type) {
		case map[interface{}]interface{}:
			nm[lkey] = copyAndInsensitiviseMap(cast.ToStringMap(v))
		case map[string]interface{}:
			nm[lkey] = copyAndInsensitiviseMap(v)
		default:
			nm[lkey] = v
		}
	}

	return nm
}

// ConvertToStruct converts an interface{} to the target struct type T.
// Can input the struct itself, a pointer to the struct, or a map[string]interface{}
func ConvertToStruct[T any](input interface{}) (T, error) {
	var out T
	tType := reflect.TypeOf(out)

	switch v := input.(type) {
	case T:
		out = v
	case *T:
		if v != nil {
			out = *v
		} else {
			return out, fmt.Errorf("%s is a nil pointer", tType.Name())
		}
	case map[string]interface{}:
		decoderConfig := mapstructure.DecoderConfig{
			Result:           &out,
			WeaklyTypedInput: true,
			ErrorUnused:      true, // Will error if there is a key in the map that is not in the struct.
		}
		decoder, err := mapstructure.NewDecoder(&decoderConfig)
		if err != nil {
			return out, err
		}

		if err := decoder.Decode(v); err != nil {
			return out, fmt.Errorf("failed to decode map to %s: %w", tType.Name(), err)
		}
	default:
		return out, fmt.Errorf("input is not of type %s, *%s, or map[string]interface{}", tType.Name(), tType.Name())
	}

	return out, nil
}
