package cacophonyconfigsync

import (
	"fmt"
	"path"
	"testing"
	"time"

	config "github.com/TheCacophonyProject/go-config"
	"github.com/TheCacophonyProject/go-config/configtest"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapServerSettingsToConfig(t *testing.T) {
	syncService := &SyncService{}

	testCases := []struct {
		name           string
		serverSettings map[string]interface{}
		expected       map[string]interface{}
	}{
		{
			name: "Map Windows settings",
			serverSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"stopRecording":  "-30m",
					"updated":        "2023-08-22T10:00:00Z",
				},
			},
			expected: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+30m",
					"stop-recording":  "-30m",
					"updated":         time.Date(2023, 8, 22, 10, 0, 0, 0, time.UTC),
				},
			},
		},
		{
			name: "Map Location settings",
			serverSettings: map[string]interface{}{
				"location": map[string]interface{}{
					"lat": "12.345",
					"lng": "67.89",
				},
			},
			expected: map[string]interface{}{
				"location": map[string]interface{}{
					"latitude":  "12.345",
					"longitude": "67.89",
				},
			},
		},
		{
			name:           "Empty server settings",
			serverSettings: map[string]interface{}{},
			expected:       map[string]interface{}{},
		},
		{
			name: "Unknown section",
			serverSettings: map[string]interface{}{
				"unknown": map[string]interface{}{
					"key": "value",
				},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Map Audio Recording settings",
			serverSettings: map[string]interface{}{
				"audioRecording": map[string]interface{}{
					"audioMode": "AudioOnly",
					"audioSeed": 42,
					"updated":   "2023-09-01T12:00:00Z",
				},
			},
			expected: map[string]interface{}{
				"audio-recording": map[string]interface{}{
					"audio-mode":  "AudioOnly",
					"random-seed": 42,
					"updated":     time.Date(2023, 9, 1, 12, 0, 0, 0, time.UTC),
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := syncService.mapServerSettingsToConfig(tc.serverSettings)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestFilterUnchangedSettings(t *testing.T) {
	syncService := &SyncService{}

	now := time.Now()
	past := now.Add(-1 * time.Hour)
	future := now.Add(1 * time.Hour)

	testCases := []struct {
		name           string
		mappedSettings map[string]interface{}
		deviceSettings map[string]interface{}
		expected       map[string]interface{}
	}{
		{
			name: "No changes",
			mappedSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+30m",
					"updated":         now,
				},
			},
			deviceSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"updated":        now,
				},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Updated time is older",
			mappedSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+30m",
					"updated":         past,
				},
			},
			deviceSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"updated":        now,
				},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Updated time is newer",
			mappedSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+40m",
					"updated":         future,
				},
			},
			deviceSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"updated":        now,
				},
			},
			expected: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+40m",
					"updated":         future,
				},
			},
		},
		{
			name: "New section",
			mappedSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+30m",
					"updated":         now,
				},
				"location": map[string]interface{}{
					"latitude":  12.345,
					"longitude": 67.890,
				},
			},
			deviceSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"updated":        now,
				},
			},
			expected: map[string]interface{}{
				"location": map[string]interface{}{
					"latitude":  12.345,
					"longitude": 67.890,
				},
			},
		},
		{
			name: "Ignore unknown sections",
			mappedSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"start-recording": "+30m",
					"updated":         now,
				},
				"unknown": map[string]interface{}{
					"key":     "value",
					"updated": now,
				},
			},
			deviceSettings: map[string]interface{}{
				"windows": map[string]interface{}{
					"startRecording": "+30m",
					"updated":        now,
				},
			},
			expected: map[string]interface{}{},
		},
		{
			name: "Audio Recording settings updated",
			mappedSettings: map[string]interface{}{
				"audio-recording": map[string]interface{}{
					"audio-mode":  "AudioAndThermal",
					"random-seed": 123,
					"updated":     future,
				},
			},
			deviceSettings: map[string]interface{}{
				"audio-recording": map[string]interface{}{
					"audioMode": "AudioOnly",
					"audioSeed": 42,
					"updated":   now,
				},
			},
			expected: map[string]interface{}{
				"audio-recording": map[string]interface{}{
					"audio-mode":  "AudioAndThermal",
					"random-seed": 123,
					"updated":     future,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := syncService.filterUnchangedSettings(tc.mappedSettings, tc.deviceSettings)
			assert.Equal(t, tc.expected, result)
		})
	}
}

type fakeAPIClient struct {
	deviceID int
}

func (f *fakeAPIClient) DeviceID() int { return f.deviceID }

func (f *fakeAPIClient) GetDeviceSettings() (map[string]any, error) { return nil, nil }

func (f *fakeAPIClient) UpdateDeviceSettings(map[string]any) (map[string]any, error) {
	return nil, nil
}

// newDeviceConfig makes a config for a device with the given id, in an in-memory fs.
func newDeviceConfig(t *testing.T, deviceID int) *config.Config {
	fs := afero.NewMemMapFs()
	config.SetFs(fs)
	configFile := path.Join(configDir, config.ConfigFileName)
	lockFile, cleanup := configtest.WriteConfigFromBytes(t, []byte(fmt.Sprintf("[device]\nid = %d\n", deviceID)), configFile, fs)
	t.Cleanup(cleanup)
	config.SetLockFilePath(lockFile)
	conf, err := config.New(configDir)
	require.NoError(t, err)
	return conf
}

func TestCheckDeviceID(t *testing.T) {
	clientsMade := 0
	defaultNewAPIClient := newAPIClient
	newAPIClient = func() (CacophonyAPIInterface, error) {
		clientsMade++
		return &fakeAPIClient{deviceID: 2}, nil
	}
	t.Cleanup(func() { newAPIClient = defaultNewAPIClient })

	// Same device: keeps the client.
	syncService := &SyncService{apiClient: &fakeAPIClient{deviceID: 1}, config: newDeviceConfig(t, 1)}
	require.NoError(t, syncService.checkDeviceID())
	assert.Equal(t, 0, clientsMade)
	assert.Equal(t, 1, syncService.apiClient.DeviceID())

	// Reregistered as device 2: authenticates as it.
	syncService.config = newDeviceConfig(t, 2)
	require.NoError(t, syncService.checkDeviceID())
	assert.Equal(t, 1, clientsMade)
	assert.Equal(t, 2, syncService.apiClient.DeviceID())
}
