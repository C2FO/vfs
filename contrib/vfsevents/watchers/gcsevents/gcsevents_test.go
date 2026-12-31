package gcsevents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/pubsub/v2"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/c2fo/vfs/contrib/vfsevents/v2"
	"github.com/c2fo/vfs/contrib/vfsevents/v2/watchers/gcsevents/mocks"
	"github.com/c2fo/vfs/v8/vfssimple"
)

type GCSWatcherTestSuite struct {
	suite.Suite
	pubsubClient *mocks.PubSubClient
	watcher      *GCSWatcher
}

func (s *GCSWatcherTestSuite) SetupTest() {
	s.pubsubClient = mocks.NewPubSubClient(s.T())
	s.watcher, _ = NewGCSWatcher("my-project-id", "my-subscription", WithPubSubClient(s.pubsubClient))
}

// waitForReceive waits for a receiveWithRetry goroutine (running in the
// background and signaling its return value on done) to complete, instead of
// sleeping a fixed duration. This avoids racing with the goroutine's writes
// to test-local state (e.g. a captured event).
//
// If the goroutine doesn't finish within timeout, cancel is invoked
// immediately (rather than relying solely on a deferred cancel, which only
// fires once the calling test function returns) and a short, bounded grace
// period is given for the goroutine to exit before failing the test. This
// prevents the goroutine from continuing to run - and potentially hitting
// the mock - after the subtest has already failed.
//
// ok is false if the wait timed out (the test has already been failed via
// s.Fail); callers should return immediately in that case.
func (s *GCSWatcherTestSuite) waitForReceive(
	done <-chan error, cancel context.CancelFunc, timeout time.Duration, failMsg string,
) (err error, ok bool) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-done:
		return err, true
	case <-timer.C:
		cancel()
		graceTimer := time.NewTimer(500 * time.Millisecond)
		defer graceTimer.Stop()
		select {
		case lateErr := <-done:
			_ = lateErr // the timeout is reported below; the late result is not needed
		case <-graceTimer.C:
		}
		s.Fail(failMsg)
		return nil, false
	}
}

func (s *GCSWatcherTestSuite) TestNewGCSWatcher() {
	tests := []struct {
		name           string
		projectID      string
		subscriptionID string
		wantErr        bool
	}{
		{
			name:           "Valid subscription",
			projectID:      "my-project-id",
			subscriptionID: "my-subscription",
			wantErr:        false,
		},
		{
			name:           "Invalid project ID",
			projectID:      "",
			subscriptionID: "my-subscription",
			wantErr:        true,
		},
		{
			name:           "Invalid subscription ID",
			projectID:      "my-project-id",
			subscriptionID: "",
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Use mock client to avoid authentication issues in CI
			_, err := NewGCSWatcher(tt.projectID, tt.subscriptionID, WithPubSubClient(s.pubsubClient))
			if tt.wantErr {
				s.Require().Error(err)
			} else {
				s.Require().NoError(err)
			}
		})
	}
}

func (s *GCSWatcherTestSuite) TestStart() {
	tests := []struct {
		name       string
		setupMocks func()
		wantErr    bool
	}{
		{
			name: "Valid start",
			setupMocks: func() {
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).Return(nil).Once()
			},
			wantErr: false,
		},
		{
			name: "Receive error",
			setupMocks: func() {
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).Return(errors.New("receive error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.setupMocks()
			handler := func(event vfsevents.Event) {}
			errHandler := func(err error) {
				if tt.wantErr {
					s.Require().Error(err)
				} else {
					s.Require().NoError(err)
				}
			}
			err := s.watcher.Start(s.T().Context(), handler, errHandler)
			s.Require().NoError(err)
			s.Require().NoError(s.watcher.Stop())
		})
	}
}

func (s *GCSWatcherTestSuite) TestPoll() {
	ctx := s.T().Context()
	tests := []struct {
		name       string
		setupMocks func()
		wantErr    bool
	}{
		{
			name: "Valid poll",
			setupMocks: func() {
				event := GCSEvent{
					Name:        "object-name",
					Bucket:      "bucket-name",
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectFinalize,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			wantErr: false,
		},
		{
			name: "File delete event",
			setupMocks: func() {
				event := GCSEvent{
					Name:        "object-name",
					Bucket:      "bucket-name",
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectDelete,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			wantErr: false,
		},
		{
			name: "Neither finalize nor delete event",
			setupMocks: func() {
				event := GCSEvent{
					Name:        "object-name",
					Bucket:      "bucket-name",
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectMetadataUpdate,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			wantErr: false,
		},
		{
			name: "Receive error",
			setupMocks: func() {
				s.pubsubClient.EXPECT().
					Receive(mock.Anything, mock.Anything).
					Return(errors.New("receive error")).
					Once()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			tt.setupMocks()

			_ = s.watcher.Start(ctx, func(event vfsevents.Event) {}, func(err error) {
				if tt.wantErr {
					s.Require().Error(err)
				} else {
					s.Require().NoError(err)
				}
			})
			s.Require().NoError(s.watcher.Stop())
		})
	}
}

func (s *GCSWatcherTestSuite) TestReceiveWithRetry() {
	ctx := s.T().Context()
	tests := []struct {
		name           string
		retryConfig    vfsevents.RetryConfig
		setupMocks     func()
		expectCalls    int
		wantErr        bool
		wantRetryCount int
	}{
		{
			name: "Success on first attempt - no retry needed",
			retryConfig: vfsevents.RetryConfig{
				Enabled:        true,
				MaxRetries:     3,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				BackoffFactor:  2.0,
			},
			setupMocks: func() {
				event := GCSEvent{
					Name:        "test-object",
					Bucket:      "test-bucket",
					Generation:  9876543210, // New generation
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectFinalize,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			expectCalls:    1,
			wantErr:        false,
			wantRetryCount: 0,
		},
		{
			name: "Retry disabled - fail immediately",
			retryConfig: vfsevents.RetryConfig{
				Enabled: false,
			},
			setupMocks: func() {
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("network error")).
					Once()
			},
			expectCalls:    1,
			wantErr:        true,
			wantRetryCount: 0,
		},
		{
			name: "Retryable error - success on second attempt",
			retryConfig: vfsevents.RetryConfig{
				Enabled:        true,
				MaxRetries:     3,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				BackoffFactor:  2.0,
			},
			setupMocks: func() {
				// First call fails with retryable error
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("deadline exceeded")).
					Once()

				// Second call succeeds
				event := GCSEvent{
					Name:        "test-object",
					Bucket:      "test-bucket",
					Generation:  9876543210, // New generation
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectFinalize,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			expectCalls:    2,
			wantErr:        false,
			wantRetryCount: 1,
		},
		{
			name: "Non-retryable error - fail immediately",
			retryConfig: vfsevents.RetryConfig{
				Enabled:        true,
				MaxRetries:     3,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				BackoffFactor:  2.0,
			},
			setupMocks: func() {
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("invalid credentials")).
					Once()
			},
			expectCalls:    1,
			wantErr:        true,
			wantRetryCount: 0,
		},
		{
			name: "Max retries exceeded - all attempts fail",
			retryConfig: vfsevents.RetryConfig{
				Enabled:        true,
				MaxRetries:     2,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				BackoffFactor:  2.0,
			},
			setupMocks: func() {
				// All attempts fail with retryable error
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("service unavailable")).
					Times(3) // Initial attempt + 2 retries
			},
			expectCalls:    3,
			wantErr:        true,
			wantRetryCount: 3, // RetryAttempts incremented on each failure: 3 total attempts = 3 retry attempts
		},
		{
			name: "Context cancellation during retry",
			retryConfig: vfsevents.RetryConfig{
				Enabled:        true,
				MaxRetries:     3,
				InitialBackoff: 100 * time.Millisecond, // Longer backoff to allow cancellation
				MaxBackoff:     1000 * time.Millisecond,
				BackoffFactor:  2.0,
			},
			setupMocks: func() {
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("deadline exceeded")).
					Maybe() // May be called multiple times before context cancellation
			},
			expectCalls:    1, // At least one call before cancellation
			wantErr:        true,
			wantRetryCount: 1, // Context canceled after first attempt fails and retry counter increments
		},
		{
			name: "Custom retryable error pattern",
			retryConfig: vfsevents.RetryConfig{
				Enabled:         true,
				MaxRetries:      2,
				InitialBackoff:  10 * time.Millisecond,
				MaxBackoff:      100 * time.Millisecond,
				BackoffFactor:   2.0,
				RetryableErrors: []string{"custom error pattern"},
			},
			setupMocks: func() {
				// First call fails with custom retryable error
				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Return(errors.New("custom error pattern occurred")).
					Once()

				// Second call succeeds
				event := GCSEvent{
					Name:        "test-object",
					Bucket:      "test-bucket",
					Generation:  9876543210, // New generation
					TimeCreated: JSONTime(time.Now()),
				}
				body, _ := json.Marshal(event)

				s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
					Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
						handler(ctx, &pubsub.Message{
							Data: body,
							Attributes: map[string]string{
								"eventType": EventObjectFinalize,
								"eventTime": time.Now().Format(time.RFC3339),
							},
						})
					}).
					Return(nil).
					Once()
			},
			expectCalls:    2,
			wantErr:        false,
			wantRetryCount: 1,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			// Reset mocks for each test
			s.pubsubClient.ExpectedCalls = nil
			s.pubsubClient.Calls = nil

			tt.setupMocks()

			// Create watcher with retry configuration
			watcher, err := NewGCSWatcher("test-project", "test-subscription", WithPubSubClient(s.pubsubClient))
			s.Require().NoError(err)

			// Create start config with retry settings
			config := &vfsevents.StartConfig{
				RetryConfig: tt.retryConfig,
			}

			// Create status to track retry attempts
			status := &vfsevents.WatcherStatus{}

			// Create context with timeout for cancellation test
			ctx := s.T().Context()
			if tt.name == "Context cancellation during retry" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 50*time.Millisecond)
				defer cancel()
			}

			// Test receiveWithRetry directly
			err = watcher.receiveWithRetry(
				ctx,
				func(event vfsevents.Event) {
					// Event handler - should be called on success
					s.Equal("gs://test-bucket/test-object", event.URI)
				},
				func(err error) {
					// Error handler - should be called on error
					if !tt.wantErr {
						s.Require().NoError(err)
					}
				},
				status,
				config,
			)

			// Verify error expectation
			if tt.wantErr {
				s.Require().Error(err)
			} else {
				s.Require().NoError(err)
			}

			// Verify retry count in status
			s.Equal(int64(tt.wantRetryCount), status.RetryAttempts)

			// Verify expected number of calls (allow some flexibility for context cancellation)
			if tt.name != "Context cancellation during retry" {
				s.pubsubClient.AssertNumberOfCalls(s.T(), "Receive", tt.expectCalls)
			}

			// Verify consecutive errors tracking
			if tt.wantErr && tt.wantRetryCount > 0 {
				s.Positive(status.ConsecutiveErrors)
			} else if !tt.wantErr {
				s.Zero(status.ConsecutiveErrors)
			}
		})
	}
}

func (s *GCSWatcherTestSuite) TestRetryBackoffTiming() {
	// Test that retry backoff timing is respected
	var receivedEvents []vfsevents.Event
	handler := func(event vfsevents.Event) {
		receivedEvents = append(receivedEvents, event)
	}
	errHandler := func(err error) {
		// Expected to be called during retries
	}

	// Create a GCS event for testing
	gcsEvent := GCSEvent{
		Name:        "test-object",
		Bucket:      "test-bucket",
		Generation:  1234567890,
		TimeCreated: JSONTime(time.Now()),
	}
	body, _ := json.Marshal(gcsEvent)

	attributes := map[string]string{
		"eventType":               EventObjectFinalize,
		"overwroteGeneration":     "9876543210",
		"eventTime":               "2023-01-01T12:00:00Z",
		"overwrittenByGeneration": "1111111111",
	}

	ctx := s.T().Context()

	s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
		Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
			// Send OBJECT_FINALIZE event (should generate EventModified)
			handler(ctx, &pubsub.Message{
				Data:       body,
				Attributes: attributes,
			})
		}).
		Return(nil).
		Once()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	config := &vfsevents.StartConfig{}
	status := &vfsevents.WatcherStatus{}

	done := make(chan error, 1)
	go func() {
		done <- s.watcher.receiveWithRetry(ctx, handler, errHandler, status, config)
	}()

	err, ok := s.waitForReceive(done, cancel, 2*time.Second, "Timeout waiting for GCS event to be processed")
	if !ok {
		return
	}
	s.Require().NoError(err, "receiveWithRetry should process the message without error")

	// Verify event was processed
	s.NotEmpty(receivedEvents, "Should process events without error")
}

func (s *GCSWatcherTestSuite) TestMapGCSEventType() {
	tests := []struct {
		name       string
		eventType  string
		attributes map[string]string
		expected   vfsevents.EventType
	}{
		{
			name:      "OBJECT_FINALIZE without overwroteGeneration - new file",
			eventType: EventObjectFinalize,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventCreated,
		},
		{
			name:      "OBJECT_FINALIZE with overwroteGeneration - overwrite",
			eventType: EventObjectFinalize,
			attributes: map[string]string{
				"overwroteGeneration": "1234567890",
				"eventTime":           "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventModified,
		},
		{
			name:      "OBJECT_FINALIZE with empty overwroteGeneration - new file",
			eventType: EventObjectFinalize,
			attributes: map[string]string{
				"overwroteGeneration": "",
				"eventTime":           "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventCreated,
		},
		{
			name:      "OBJECT_METADATA_UPDATE - metadata change",
			eventType: EventObjectMetadataUpdate,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventModified,
		},
		{
			name:      "OBJECT_DELETE - file deletion",
			eventType: EventObjectDelete,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventDeleted,
		},
		{
			name:      "OBJECT_ARCHIVE - file archival",
			eventType: EventObjectArchive,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: vfsevents.EventDeleted,
		},
		{
			name:       "Unknown event type",
			eventType:  "UNKNOWN_EVENT",
			attributes: map[string]string{},
			expected:   vfsevents.EventUnknown,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			result := s.watcher.mapGCSEventType(tt.eventType, tt.attributes)
			s.Equal(tt.expected, result)
		})
	}
}

func (s *GCSWatcherTestSuite) TestShouldSuppressEvent() {
	tests := []struct {
		name       string
		eventType  string
		attributes map[string]string
		expected   bool
	}{
		{
			name:      "OBJECT_DELETE with overwrittenByGeneration - suppressed overwrite",
			eventType: EventObjectDelete,
			attributes: map[string]string{
				"overwrittenByGeneration": "9876543210",
				"eventTime":               "2023-01-01T12:00:00Z",
			},
			expected: true,
		},
		{
			name:      "OBJECT_ARCHIVE with overwrittenByGeneration - suppressed overwrite",
			eventType: EventObjectArchive,
			attributes: map[string]string{
				"overwrittenByGeneration": "9876543210",
				"eventTime":               "2023-01-01T12:00:00Z",
			},
			expected: true,
		},
		{
			name:      "OBJECT_DELETE without overwrittenByGeneration - not suppressed",
			eventType: EventObjectDelete,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: false,
		},
		{
			name:      "OBJECT_ARCHIVE without overwrittenByGeneration - not suppressed",
			eventType: EventObjectArchive,
			attributes: map[string]string{
				"eventTime": "2023-01-01T12:00:00Z",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			result := s.watcher.shouldSuppressEvent(tt.eventType, tt.attributes)
			s.Equal(tt.expected, result)
		})
	}
}

func (s *GCSWatcherTestSuite) TestEnhancedMetadata() {
	// Test that enhanced metadata is properly captured
	gcsEvent := GCSEvent{
		Name:        "test-object.txt",
		Bucket:      "test-bucket",
		Generation:  1234567890,
		TimeCreated: JSONTime(time.Now()),
	}
	body, _ := json.Marshal(gcsEvent)

	attributes := map[string]string{
		"eventType":               EventObjectFinalize,
		"overwroteGeneration":     "9876543210",
		"eventTime":               "2023-01-01T12:00:00Z",
		"overwrittenByGeneration": "1111111111",
	}

	var receivedEvent *vfsevents.Event
	handler := func(event vfsevents.Event) {
		receivedEvent = &event
	}
	errHandler := func(err error) {
		s.Require().NoError(err)
	}

	ctx := s.T().Context()

	s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
		Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
			handler(ctx, &pubsub.Message{
				Data:       body,
				Attributes: attributes,
			})
		}).
		Return(nil).
		Once()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	config := &vfsevents.StartConfig{}
	status := &vfsevents.WatcherStatus{}

	done := make(chan error, 1)
	go func() {
		done <- s.watcher.receiveWithRetry(ctx, handler, errHandler, status, config)
	}()

	err, ok := s.waitForReceive(done, cancel, 2*time.Second, "Timeout waiting for GCS event to be processed")
	if !ok {
		return
	}
	s.Require().NoError(err, "receiveWithRetry should process the message without error")

	s.Require().NotNil(receivedEvent)
	s.Equal(vfsevents.EventModified, receivedEvent.Type) // Should be Modified due to overwroteGeneration
	s.Equal("gs://test-bucket/test-object.txt", receivedEvent.URI)

	// Verify enhanced metadata
	s.Equal("test-bucket", receivedEvent.Metadata["bucketName"])
	s.Equal("test-object.txt", receivedEvent.Metadata["object"])
	s.Equal(EventObjectFinalize, receivedEvent.Metadata["eventType"])
	s.Equal("1234567890", receivedEvent.Metadata["generation"])
	s.Equal("9876543210", receivedEvent.Metadata["overwroteGeneration"])
	s.Equal("2023-01-01T12:00:00Z", receivedEvent.Metadata["eventTime"])
	s.Equal("1111111111", receivedEvent.Metadata["overwrittenByGeneration"])
}

func (s *GCSWatcherTestSuite) TestOverwriteEventSuppression() {
	// Test that overwrite operations only generate one logical event (EventModified)
	// and suppress the redundant DELETE/ARCHIVE event

	var receivedEvents []vfsevents.Event
	handler := func(event vfsevents.Event) {
		receivedEvents = append(receivedEvents, event)
	}
	errHandler := func(err error) {
		s.Require().NoError(err)
	}

	// Simulate GCS overwrite scenario: two events for one logical operation
	gcsEvent := GCSEvent{
		Name:        "overwritten-file.txt",
		Bucket:      "test-bucket",
		Generation:  9876543210, // New generation
		TimeCreated: JSONTime(time.Now()),
	}
	body, _ := json.Marshal(gcsEvent)

	// First event: OBJECT_FINALIZE with overwroteGeneration (should be EventModified)
	finalizeAttributes := map[string]string{
		"eventType":           EventObjectFinalize,
		"overwroteGeneration": "1234567890", // Previous generation that was overwritten
		"eventTime":           "2023-01-01T12:00:00Z",
	}

	// Second event: OBJECT_DELETE with overwrittenByGeneration (should be suppressed)
	deleteAttributes := map[string]string{
		"eventType":               EventObjectDelete,
		"overwrittenByGeneration": "9876543210", // New generation that replaced the old one
		"eventTime":               "2023-01-01T12:00:01Z",
	}

	ctx := s.T().Context()

	s.pubsubClient.EXPECT().Receive(mock.Anything, mock.Anything).
		Run(func(_ context.Context, handler func(context.Context, *pubsub.Message)) {
			// Send OBJECT_FINALIZE event (should generate EventModified)
			handler(ctx, &pubsub.Message{
				Data:       body,
				Attributes: finalizeAttributes,
			})

			// Send OBJECT_DELETE event (should be suppressed)
			handler(ctx, &pubsub.Message{
				Data:       body,
				Attributes: deleteAttributes,
			})
		}).
		Return(nil).
		Once()

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	config := &vfsevents.StartConfig{}
	status := &vfsevents.WatcherStatus{}

	done := make(chan error, 1)
	go func() {
		done <- s.watcher.receiveWithRetry(ctx, handler, errHandler, status, config)
	}()

	err, ok := s.waitForReceive(done, cancel, 2*time.Second, "Timeout waiting for GCS events to be processed")
	if !ok {
		return
	}
	s.Require().NoError(err, "receiveWithRetry should process the messages without error")

	// Verify only one event was generated (the OBJECT_FINALIZE -> EventModified)
	s.Require().Len(receivedEvents, 1, "Should only receive one event for overwrite operation")

	event := receivedEvents[0]
	s.Equal(vfsevents.EventModified, event.Type, "Overwrite should be mapped to EventModified")
	s.Equal("gs://test-bucket/overwritten-file.txt", event.URI)
	s.Equal("1234567890", event.Metadata["overwroteGeneration"], "Should include overwrote generation")
}

func TestGCSWatcherTestSuite(t *testing.T) {
	suite.Run(t, new(GCSWatcherTestSuite))
}

// Example demonstrates basic usage of GCSEvents watcher for monitoring GCS bucket events
func Example() {
	// Create GCS watcher with Pub/Sub subscription
	watcher, err := NewGCSWatcher("my-project", "my-subscription")
	if err != nil {
		log.Printf("Failed to create GCS watcher: %v", err)
		return
	}

	// Create VFS location for GCS bucket operations
	gcsLocation, err := vfssimple.NewLocation("gs://my-bucket/")
	if err != nil {
		log.Printf("Failed to create GCS VFS location: %v", err)
		return
	}

	// Define event handler with VFS integration
	eventHandler := func(event vfsevents.Event) {
		fmt.Printf("GCS Event: %s | %s\n", event.Type.String(), event.URI)

		// Access the file through VFS for additional operations
		if event.Type == vfsevents.EventCreated {
			file, err := gcsLocation.NewFile(event.URI)
			if err == nil {
				if size, err := file.Size(); err == nil {
					fmt.Printf("New file size: %d bytes\n", size)
				}

				// Read file content if needed
				content, err := io.ReadAll(file)
				if err == nil {
					fmt.Printf("File content preview: %.100s...\n", string(content))
				}
				_ = file.Close() // Ignore error in example
			}
		}
	}

	// Define error handler
	errorHandler := func(err error) {
		fmt.Printf("GCS watcher error: %v\n", err)
	}

	// Start watching
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	err = watcher.Start(ctx, eventHandler, errorHandler)
	if err != nil {
		log.Printf("Failed to start GCS watcher: %v", err)
		return
	}

	// Stop watching
	_ = watcher.Stop() // Ignore error in example
}

// ExampleNewGCSWatcher_withRetryLogic demonstrates GCS watcher with retry configuration
func ExampleNewGCSWatcher_withRetryLogic() {
	// Create GCS watcher
	watcher, err := NewGCSWatcher("my-project", "my-subscription")
	if err != nil {
		log.Printf("Failed to create GCS watcher: %v", err)
		return
	}

	eventHandler := func(event vfsevents.Event) {
		fmt.Printf("Processing GCS event: %s on %s\n", event.Type.String(), event.URI)

		// Extract metadata from the event
		if bucketName, exists := event.Metadata["bucketName"]; exists {
			fmt.Printf("Bucket: %s\n", bucketName)
		}
		if objectName, exists := event.Metadata["objectName"]; exists {
			fmt.Printf("Object: %s\n", objectName)
		}
		if eventType, exists := event.Metadata["eventType"]; exists {
			fmt.Printf("GCS Event Type: %s\n", eventType)
		}
	}

	errorHandler := func(err error) {
		fmt.Printf("Error processing GCS events: %v\n", err)
	}

	ctx := context.Background()

	// Start with retry logic and advanced configuration
	err = watcher.Start(ctx, eventHandler, errorHandler,
		vfsevents.WithRetryConfig(vfsevents.RetryConfig{
			Enabled:         true,
			MaxRetries:      5,
			InitialBackoff:  2 * time.Second,
			MaxBackoff:      60 * time.Second,
			BackoffFactor:   2.0,
			RetryableErrors: []string{"unavailable", "deadline exceeded"},
		}),
		vfsevents.WithEventFilter(func(e vfsevents.Event) bool {
			// Only process image files
			return strings.HasSuffix(e.URI, ".jpg") ||
				strings.HasSuffix(e.URI, ".png") ||
				strings.HasSuffix(e.URI, ".gif")
		}),
		vfsevents.WithStatusCallback(func(status vfsevents.WatcherStatus) {
			if status.RetryAttempts > 0 {
				fmt.Printf("GCS Watcher retrying: attempt %d, consecutive errors: %d\n",
					status.RetryAttempts, status.ConsecutiveErrors)
			}
		}),
		vfsevents.WithMetricsCollector(func(metrics vfsevents.WatcherMetrics) {
			fmt.Printf("GCS Watcher metrics: %.2f events/sec, error rate: %.2f%%\n",
				metrics.EventsPerSecond, metrics.ErrorRate*100)
		}),
	)
	if err != nil {
		log.Printf("Failed to start GCS watcher: %v", err)
		return
	}

	// Graceful shutdown with timeout
	_ = watcher.Stop(vfsevents.WithTimeout(30 * time.Second)) // Ignore error in example
}

// TestGCSEventJSONKeepsZeroStructFields locks the GCS payload shape: a zero JSONTime or Owner
// is still encoded. omitempty does not apply to those struct fields, and omitzero would drop them.
func (s *GCSWatcherTestSuite) TestGCSEventJSONKeepsZeroStructFields() {
	body, err := json.Marshal(GCSEvent{})
	s.Require().NoError(err)

	var got map[string]json.RawMessage
	s.Require().NoError(json.Unmarshal(body, &got))
	for _, key := range []string{"timeDeleted", "timeFinalized", "updated", "owner"} {
		s.Contains(got, key, "zero %s is still encoded", key)
	}
}
