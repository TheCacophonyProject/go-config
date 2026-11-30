package config

import (
	"context"
	"math/rand"
	"path"
	"sync"
	"testing"
	"time"

	"github.com/TheCacophonyProject/go-config/configtest"
	toml "github.com/pelletier/go-toml"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wawandco/fako"
)

func TestDefaults(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	location := DefaultWindowLocation()
	assert.NoError(t, conf.Unmarshal(LocationKey, &location))
	assert.Equal(t, DefaultWindowLocation(), location)
}

func TestLoadingPublicKeys(t *testing.T) {
	defer newFs(t, "./test-files/test.toml")()

	c, err := New(DefaultConfigDir)
	require.NoError(t, err)

	_, err = c.GetAllValues()
	require.NoError(t, err)
}

func TestReadingConfigInDir(t *testing.T) {
	defer newFs(t, "./test-files/test.toml")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	var device Device
	deviceChanges := Device{}
	deviceChanges.ID = 789
	assert.NoError(t, conf.Unmarshal(DeviceKey, &device))
	assert.Equal(t, deviceChanges, device)

	windows := DefaultWindows()
	windowChanges := windows
	windowChanges.StartRecording = "+1s"
	assert.NoError(t, conf.Unmarshal(WindowsKey, &windows))
	assert.Equal(t, windowChanges, windows)

	var location Location
	locationChanges := Location{}
	locationChanges.Accuracy = 543
	assert.NoError(t, conf.Unmarshal(LocationKey, &location))
	assert.Equal(t, locationChanges, location)

	windowLocation := DefaultWindowLocation()
	windowLocationChanges := DefaultWindowLocation()
	windowLocationChanges.Accuracy = 543
	assert.NoError(t, conf.Unmarshal(LocationKey, &windowLocation))
	assert.Equal(t, windowLocationChanges, windowLocation)

	testHosts := DefaultTestHosts()
	testHostsChanges := DefaultTestHosts()
	testHostsChanges.PingRetries = 333
	assert.NoError(t, conf.Unmarshal(TestHostsKey, &testHosts))
	assert.Equal(t, testHostsChanges, testHosts)

	var battery Battery
	batteryChanges := Battery{}
	assert.NoError(t, conf.Unmarshal(BatteryKey, &battery))
	assert.Equal(t, batteryChanges, battery)

	modemd := DefaultModemd()
	modemdChanges := DefaultModemd()
	modemdChanges.ConnectionTimeout = time.Second * 21
	assert.NoError(t, conf.Unmarshal(ModemdKey, &modemd))
	assert.Equal(t, modemdChanges, modemd)

	lepton := DefaultLepton()
	leptonChanges := DefaultLepton()
	leptonChanges.SPISpeed = 2
	assert.NoError(t, conf.Unmarshal(LeptonKey, &lepton))
	assert.Equal(t, leptonChanges, lepton)

	thermalRecorder := DefaultThermalRecorder()
	thermalRecorderChanges := thermalRecorder
	thermalRecorderChanges.MaxSecs = 321
	assert.NoError(t, conf.Unmarshal(ThermalRecorderKey, &thermalRecorder))
	assert.Equal(t, thermalRecorderChanges, thermalRecorder)

	thermalThrottler := DefaultThermalThrottler()
	thermalThrottlerChanges := DefaultThermalThrottler()
	thermalThrottlerChanges.BucketSize = time.Second * 16
	assert.NoError(t, conf.Unmarshal(ThermalThrottlerKey, &thermalThrottler))
	assert.Equal(t, thermalThrottlerChanges, thermalThrottler)

	ports := DefaultPorts()
	portsChanges := DefaultPorts()
	portsChanges.Managementd = 3
	assert.NoError(t, conf.Unmarshal(PortsKey, &ports))
	assert.Equal(t, portsChanges, ports)

	var secrets Secrets
	secretsChanges := Secrets{}
	secretsChanges.DevicePassword = "pass"
	assert.NoError(t, conf.Unmarshal(SecretsKey, &secrets))
	assert.Equal(t, secretsChanges, secrets)

	thermalMotion := DefaultThermalMotion("")
	thermalMotionChanges := DefaultThermalMotion("")
	thermalMotionChanges.TempThresh = 398
	assert.NoError(t, conf.Unmarshal(ThermalMotionKey, &thermalMotion))
	assert.Equal(t, thermalMotionChanges, thermalMotion)

	audio := DefaultAudioBait()
	audioChanges := DefaultAudioBait()
	audioChanges.Card = 1
	assert.NoError(t, conf.Unmarshal(AudioBaitKey, &audio))
	assert.Equal(t, audioChanges, audio)

	audioRec := DefaultAudioRecording()
	audioRecChanges := DefaultAudioRecording()
	audioRecChanges.AudioMode = "AudioOnly"
	assert.NoError(t, conf.Unmarshal(AudioRecordingKey, &audioRec))
	assert.Equal(t, audioRecChanges, audioRec)

	setup := DefaultDeviceSetup()
	setupChanges := DefaultDeviceSetup()
	assert.NoError(t, conf.Unmarshal(DeviceSetupKey, &setup))
	assert.Equal(t, setup, setupChanges)

	salt := DefaultSalt()
	saltChanges := DefaultSalt()
	assert.NoError(t, conf.Unmarshal(SaltKey, &salt))
	assert.Equal(t, salt, saltChanges)
}

func TestSettingInvalidKeys(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	w := randomWindows()
	require.NoError(t, conf.Set(WindowsKey, w))
	m := map[string]interface{}{
		"invalid-key": "a value",
	}
	require.Error(t, conf.SetFromMap(WindowsKey, m, false))
	require.NoError(t, conf.SetFromMap(WindowsKey, m, true))
	require.Equal(t, "a value", conf.Get("windows.invalid-key"))
}

func TestWriting(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	conf2, err := New(DefaultConfigDir)
	require.NoError(t, err)

	d := randomDevice()
	w := randomWindows()
	l := randomLocation()
	h := randomTestHosts()
	require.NoError(t, conf.Set(DeviceKey, d))
	require.NoError(t, conf2.Set(WindowsKey, w))
	require.NoError(t, conf.Set(LocationKey, &l))
	require.NoError(t, conf2.Set(TestHostsKey, &h))
	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)
	d2 := Device{}
	require.NoError(t, conf.Unmarshal(DeviceKey, &d2))
	w2 := Windows{}
	require.NoError(t, conf.Unmarshal(WindowsKey, &w2))
	l2 := Location{}
	require.NoError(t, conf.Unmarshal(LocationKey, &l2))
	h2 := TestHosts{}
	require.NoError(t, conf.Unmarshal(TestHostsKey, &h2))

	require.Equal(t, d, d2)
	equalWindows(t, w, w2)
	equalLocation(t, l, l2)
	require.Equal(t, h, h2)
}

func TestClearSection(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	l := randomLocation()
	w := randomWindows()
	require.NoError(t, conf.Set(LocationKey, &l))
	require.NoError(t, conf.Set(WindowsKey, &w))
	require.NoError(t, conf.Unset(LocationKey+".latitude"))
	require.Error(t, conf.Unset(LocationKey+".latitude.foo"))
	require.NoError(t, conf.Unset(LocationKey+".bar"))
	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)
	l2 := Location{}
	require.NoError(t, conf.Unmarshal(LocationKey, &l2))

	w2 := Windows{}
	require.NoError(t, conf.Unmarshal(WindowsKey, &w2))
	l.Latitude = 0
	equalLocation(t, l, l2)
	equalWindows(t, w, w2)
}

func TestClear(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	l := randomLocation()
	w := randomWindows()
	require.NoError(t, conf.Set(LocationKey, &l))
	require.NoError(t, conf.Set(WindowsKey, &w))
	require.NoError(t, conf.Unset(LocationKey))
	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)
	l2 := Location{}
	require.NoError(t, conf.Unmarshal(LocationKey, &l2))

	w2 := Windows{}
	require.NoError(t, conf.Unmarshal(WindowsKey, &w2))
	equalLocation(t, Location{}, l2)
	equalWindows(t, w, w2)
}

func TestFileLock(t *testing.T) {
	defer newFs(t, "")()
	lockTimeout = time.Millisecond * 100

	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	conf2, err := New(DefaultConfigDir)
	require.NoError(t, err)

	require.NoError(t, conf.getFileLock())
	require.Equal(t, context.DeadlineExceeded, conf2.getFileLock())
	conf.fileLock.Unlock()
	require.NoError(t, conf2.getFileLock())
}

func TestSettingUpdated(t *testing.T) {
	defer newFs(t, "")()
	newNow()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	require.NoError(t, conf.Set(DeviceKey, randomDevice()))
	require.Equal(t, conf.Get(DeviceKey+".updated"), now())
}

func TestMapToLocation(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	newNow()
	locationMap := map[string]interface{}{
		"latitude":  "27.123",
		"timestamp": now().Format(TimeFormat),
	}
	locationExpected := Location{
		Latitude:  27.123,
		Timestamp: now(),
	}
	var location Location
	require.NoError(t, conf.SetFromMap(LocationKey, locationMap, false))
	require.NoError(t, conf.Unmarshal(LocationKey, &location))
	equalLocation(t, locationExpected, location)
}

func TestThreadSafe(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	var wg sync.WaitGroup
	errCh := make(chan error, 1000)

	for range 1000 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := conf.Set(DeviceKey, randomDevice()); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err) // fails the test on first error
	}
}

func TestInvalidSection(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	require.Error(t, conf.SetField("invalid-section", "key", "value", false))
}

func TestValidationFailOnSettingMultipleSections(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	d := randomDevice()
	w := randomWindows()
	l := randomLocation()
	h := randomTestHosts()
	l.Longitude = 200 // Should fail, making it invalid an no sections should be set

	err = conf.SetMultipleSections(map[string]interface{}{
		DeviceKey:    d,
		WindowsKey:   w,
		LocationKey:  l,
		TestHostsKey: h,
	})

	require.Error(t, err)

	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)
	d2 := Device{}
	require.NoError(t, conf.Unmarshal(DeviceKey, &d2))
	w2 := Windows{}
	require.NoError(t, conf.Unmarshal(WindowsKey, &w2))
	l2 := Location{}
	require.NoError(t, conf.Unmarshal(LocationKey, &l2))
	h2 := TestHosts{}
	require.NoError(t, conf.Unmarshal(TestHostsKey, &h2))

	require.NotEqual(t, d, d2)
	notEqualWindows(t, w, w2)
	notEqualLocation(t, l, l2)
	require.NotEqual(t, h, h2)
}

func TestSettingMultipleSections(t *testing.T) {
	defer newFs(t, "")()
	// Start with the sections already in the config file, as setting existing
	// sections used to lose all but the last two set.
	writeConfigFile(t)
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	newNow()
	d := randomDevice()
	w := randomWindows()
	l := randomLocation()
	h := randomTestHosts()

	err = conf.SetMultipleSections(map[string]interface{}{
		DeviceKey:    d,
		WindowsKey:   w,
		LocationKey:  l,
		TestHostsKey: h,
	})

	require.NoError(t, err)

	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)
	d2 := Device{}
	require.NoError(t, conf.Unmarshal(DeviceKey, &d2))
	w2 := Windows{}
	require.NoError(t, conf.Unmarshal(WindowsKey, &w2))
	l2 := Location{}
	require.NoError(t, conf.Unmarshal(LocationKey, &l2))
	h2 := TestHosts{}
	require.NoError(t, conf.Unmarshal(TestHostsKey, &h2))

	require.Equal(t, d, d2)
	equalWindows(t, w, w2)
	equalLocation(t, l, l2)
	require.Equal(t, h, h2)
}

func TestNotWritingZeroValues(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	newNow()
	locationMap := map[string]interface{}{
		"lAtitUde": "28.283",
	}
	locationMapExpected := map[string]interface{}{
		"latitude": float32(28.283),
		"updated":  now(),
	}
	require.NoError(t, conf.SetFromMap(LocationKey, locationMap, false))
	require.Equal(t, locationMapExpected, (conf.v.AllSettings()[LocationKey]))
}

func TestMapToAudio(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	audioMap := map[string]interface{}{
		"directory":      "/audio/directory",
		"card":           "4",
		"volume-control": "audio volume control",
	}
	audioExpected := AudioBait{
		Dir:           "/audio/directory",
		Card:          4,
		VolumeControl: "audio volume control",
	}
	checkWritingMap(t, AudioBaitKey, &AudioBait{}, &audioExpected, audioMap, conf)
}

func TestMapToBattery(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	batteryMap := map[string]any{"chemistry": "lipo"}
	batteryExpected := Battery{Chemistry: ChemistryLiPo}
	checkWritingMap(t, BatteryKey, &Battery{}, &batteryExpected, batteryMap, conf)
}

func TestMapToDevice(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	deviceMap := map[string]interface{}{"Group": "a-group"}
	deviceExpected := Device{Group: "a-group"}
	checkWritingMap(t, DeviceKey, &Device{}, &deviceExpected, deviceMap, conf)
}

func TestMapToModemd(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	modemdMap := map[string]interface{}{
		"test-interval": "10m4s",
		"modems":        []map[string]interface{}{{"name": "modem name"}},
	}
	modemdExpected := Modemd{
		TestInterval: 10*time.Minute + 4*time.Second,
		Modems:       []Modem{{Name: "modem name"}},
	}
	checkWritingMap(t, ModemdKey, &Modemd{}, &modemdExpected, modemdMap, conf)
}

func TestSetField(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	audio := AudioBait{
		Dir:           "/audio/directory",
		Card:          4,
		VolumeControl: "audio volume control",
	}
	require.NoError(t, conf.Set(AudioBaitKey, audio))

	require.NoError(t, conf.SetField(AudioBaitKey, "card", "5", false))
	require.Error(t, conf.SetField(AudioBaitKey, "not-a-key", "5", false))

	var audio2 AudioBait
	require.NoError(t, conf.Unmarshal(AudioBaitKey, &audio2))

	audioExpected := AudioBait{
		Dir:           "/audio/directory",
		Card:          5,
		VolumeControl: "audio volume control",
	}

	require.Equal(t, audioExpected, audio2)
}

func TestLocation(t *testing.T) {
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	require.Error(t, conf.Set(LocationKey, Location{Latitude: 91, Longitude: 0}))
	require.Error(t, conf.Set(LocationKey, Location{Latitude: -91, Longitude: 0}))
	require.NoError(t, conf.Set(LocationKey, Location{Latitude: 90, Longitude: 0}))
	require.NoError(t, conf.Set(LocationKey, Location{Latitude: -90, Longitude: 0}))

	require.Error(t, conf.Set(LocationKey, Location{Latitude: 0, Longitude: -181}))
	require.Error(t, conf.Set(LocationKey, Location{Latitude: 0, Longitude: 181}))
	require.NoError(t, conf.Set(LocationKey, Location{Latitude: 0, Longitude: -180}))
	require.NoError(t, conf.Set(LocationKey, Location{Latitude: 0, Longitude: 180}))

	// Should fail as it has an invalid field.
	require.Error(t, conf.Set(LocationKey, map[string]interface{}{
		"latitude":  0,
		"longitude": 0,
		"not-a-key": "foo",
	}))

	require.NoError(t, conf.Set(LocationKey, map[string]interface{}{
		"latitude":  0,
		"longitude": 0,
	}))

}

func TestOverwritingMaps(t *testing.T) {
	// When writing to a map, it had been keeping the old values.
	// This is to test that the map gets overwritten when writing a new value, not just added to.
	defer newFs(t, "")()
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)

	// Make multiple writes to a map
	config1 := map[string]any{"trap": map[string]any{"target-species": map[string]any{"dog": int64(90)}}}
	config2 := map[string]any{"trap": map[string]any{"target-species": map[string]any{"cat": int64(90)}}}
	err = conf.SetMultipleSections(config1)
	require.NoError(t, err)
	//conf.Unset("trap.target-species")
	err = conf.SetMultipleSections(config2)
	require.NoError(t, err)

	// Read the config back
	conf, err = New(DefaultConfigDir)
	require.NoError(t, err)

	configExpected := config2
	actualConfig := conf.v.AllSettings()
	delete(actualConfig["trap"].(map[string]any), "updated")

	require.Equal(t, configExpected, actualConfig)
}

func checkWritingMap(
	t *testing.T,
	key string,
	s, expected any,
	m map[string]any,
	conf *Config,
) {
	require.NoError(t, conf.SetFromMap(key, m, false))
	require.NoError(t, conf.Unmarshal(key, s))

	// Special handling for Battery type - ignore Updated field
	if battery, ok := s.(*Battery); ok {
		expectedBattery := expected.(*Battery)
		// Compare all fields except Updated
		require.Equal(t, expectedBattery.Chemistry, battery.Chemistry)
		require.Equal(t, expectedBattery.ManualCellCount, battery.ManualCellCount)
		require.Equal(t, expectedBattery.ManuallyConfigured, battery.ManuallyConfigured)
		require.Equal(t, expectedBattery.MinimumVoltageDetection, battery.MinimumVoltageDetection)
		require.Equal(t, expectedBattery.DepletionHistoryHours, battery.DepletionHistoryHours)
		require.Equal(t, expectedBattery.DepletionWarningHours, battery.DepletionWarningHours)
		// Updated field is set automatically - just verify it's not nil
		require.NotNil(t, battery.Updated)
	} else {
		require.Equal(t, expected, s)
	}
}

func newFs(t *testing.T, configFile string) func() {
	writeEvents = false
	fs := afero.NewMemMapFs()
	SetFs(fs)
	fsConfigFile := path.Join(DefaultConfigDir, ConfigFileName)
	lockFileFunc, cleanupFunc := configtest.WriteConfigFromFile(t, configFile, fsConfigFile, fs)
	SetLockFilePath(lockFileFunc)
	return cleanupFunc
}

// writeConfigFile writes random device, windows, location and test-hosts
// sections straight to the test config file.
func writeConfigFile(t *testing.T) {
	sections := map[string]interface{}{
		DeviceKey:    randomDevice(),
		WindowsKey:   randomWindows(),
		LocationKey:  randomLocation(),
		TestHostsKey: randomTestHosts(),
	}
	configMap := map[string]interface{}{}
	for key, value := range sections {
		m, err := interfaceToMap(value)
		require.NoError(t, err)
		configMap[key] = m
	}
	tree, err := toml.TreeFromMap(configMap)
	require.NoError(t, err)
	b, err := tree.Marshal()
	require.NoError(t, err)
	require.NoError(t, afero.WriteFile(fs, path.Join(DefaultConfigDir, ConfigFileName), b, 0644))
}

func newNow() {
	n := time.Now()
	now = func() time.Time {
		return n
	}
}

func randomDevice() (d Device) {
	fako.Fuzz(&d)
	return
}

func randomWindows() Windows {
	// Repliates how the time is formatted in the config file
	updated, err := time.Parse(time.RFC3339, time.Now().Format(time.RFC3339))
	if err != nil {
		panic(err)
	}
	return Windows{
		StartRecording: randomDuration(),
		StopRecording:  randomDuration(),
		Updated:        updated,
	}
}

func randomDuration() string {
	durations := []string{"-30m", "+30m", "12:00", "13:00"}
	return durations[rand.Intn(len(durations))]
}

func randomLocation() Location {
	return Location{
		Accuracy:  float32(rand.Float64()),
		Longitude: float32(rand.Float64()*360 - 180),
		Latitude:  float32(rand.Float64()*180 - 90),
		Timestamp: now(),
		Altitude:  float32(rand.Float64()),
	}
}

func equalLocation(t *testing.T, l1, l2 Location) {
	require.Equal(t, l1.Accuracy, l2.Accuracy)
	require.Equal(t, l1.Altitude, l2.Altitude)
	require.Equal(t, l1.Latitude, l2.Latitude)
	require.Equal(t, l1.Longitude, l2.Longitude)
	require.Equal(t, l1.Timestamp.Unix(), l2.Timestamp.Unix())
}

func notEqualLocation(t *testing.T, l1, l2 Location) {
	require.NotEqual(t, l1.Accuracy, l2.Accuracy)
	require.NotEqual(t, l1.Altitude, l2.Altitude)
	require.NotEqual(t, l1.Latitude, l2.Latitude)
	require.NotEqual(t, l1.Longitude, l2.Longitude)
	require.NotEqual(t, l1.Timestamp.Unix(), l2.Timestamp.Unix())
}

func equalWindows(t *testing.T, w1, w2 Windows) {
	require.Equal(t, w1.StartRecording, w2.StartRecording)
	require.Equal(t, w1.StopRecording, w2.StopRecording)
	require.Equal(t, w1.Updated.Unix(), w2.Updated.Unix())
}

func notEqualWindows(t *testing.T, w1, w2 Windows) {
	require.NotEqual(t, w1.StartRecording, w2.StartRecording)
	require.NotEqual(t, w1.StopRecording, w2.StopRecording)
	require.NotEqual(t, w1.Updated.Unix(), w2.Updated.Unix())
}

func randomTestHosts() TestHosts {
	return TestHosts{
		URLs:         []string{randString(10), randString(20), randString(15)},
		PingRetries:  int(randSrc.Int63()),
		PingWaitTime: time.Duration(randSrc.Int63()) * time.Second,
	}
}

// Random string
const (
	chars       = "abcdefghijklmnopqrstuvwxyz0123456789"
	charIdxBits = 6                  // 6 bits to represent a char index
	charIdxMax  = 63 / charIdxBits   // # of char indices fitting in 63 bits
	charIdxMask = 1<<charIdxBits - 1 // All 1-bits, as many as charIdxBits
)

var randSrc = rand.NewSource(time.Now().UnixNano())

func randString(n int) string {
	b := make([]byte, n)
	// A randSrc.Int63() generates 63 random bits, enough for charIdxMax characters!
	for i, cache, remain := n-1, randSrc.Int63(), charIdxMax; i >= 0; {
		if remain == 0 {
			cache, remain = randSrc.Int63(), charIdxMax
		}
		if idx := int(cache & charIdxMask); idx < len(chars) {
			b[i] = chars[idx]
			i--
		}
		cache >>= charIdxBits
		remain--
	}
	return string(b)
}

// newFsWithConfig is newFs with a config file with the given content.
func newFsWithConfig(t *testing.T, content string) {
	writeEvents = false
	fs := afero.NewMemMapFs()
	SetFs(fs)
	lockFileFunc, cleanupFunc := configtest.WriteConfigFromBytes(t, []byte(content), path.Join(DefaultConfigDir, ConfigFileName), fs)
	SetLockFilePath(lockFileFunc)
	t.Cleanup(cleanupFunc)
}

const sectionsToChange = `
[thermal-recorder]
use-low-power-mode = false
[audio-recording]
audio-mode = "Disabled"
[windows]
start-recording = "09:00"
stop-recording = "17:00"
`

func checkChangedSections(t *testing.T) {
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	var thermal ThermalRecorder
	require.NoError(t, conf.Unmarshal(ThermalRecorderKey, &thermal))
	assert.True(t, thermal.UseLowPowerMode)
	var audio AudioRecording
	require.NoError(t, conf.Unmarshal(AudioRecordingKey, &audio))
	assert.Equal(t, "AudioOnly", audio.AudioMode)
	var windows Windows
	require.NoError(t, conf.Unmarshal(WindowsKey, &windows))
	assert.Equal(t, "22:00", windows.StartRecording)
}

func TestSetSectionsThenWrite(t *testing.T) {
	// Setting sections one after another and writing them at once, as
	// cacophony-config-sync does, had been losing the first ones set.
	newFsWithConfig(t, sectionsToChange)
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	conf.AutoWrite = false
	require.NoError(t, conf.SetFromMap(ThermalRecorderKey, map[string]any{"use-low-power-mode": true}, false))
	require.NoError(t, conf.SetFromMap(AudioRecordingKey, map[string]any{"audio-mode": "AudioOnly"}, false))
	require.NoError(t, conf.SetFromMap(WindowsKey, map[string]any{"start-recording": "22:00", "stop-recording": "06:00"}, false))
	require.NoError(t, conf.Write())
	checkChangedSections(t)
}

func TestSetMultipleSections(t *testing.T) {
	newFsWithConfig(t, sectionsToChange)
	conf, err := New(DefaultConfigDir)
	require.NoError(t, err)
	require.NoError(t, conf.SetMultipleSections(map[string]any{
		ThermalRecorderKey: map[string]any{"use-low-power-mode": true},
		AudioRecordingKey:  map[string]any{"audio-mode": "AudioOnly"},
		WindowsKey:         map[string]any{"start-recording": "22:00", "stop-recording": "06:00"},
	}))
	checkChangedSections(t)
}
