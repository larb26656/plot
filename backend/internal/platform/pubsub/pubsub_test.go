package pubsub_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/larb26656/plot/backend/internal/platform/pubsub"
)

func TestBusDeliversEventsToEverySubscriber(t *testing.T) {
	// Arrange
	bus := pubsub.NewBus[int]()
	first := bus.Subscribe()
	second := bus.Subscribe()

	// Act
	bus.Publish(1)
	bus.Publish(2)

	// Assert
	require.Equal(t, 1, <-first.Events())
	require.Equal(t, 2, <-first.Events())
	require.Equal(t, 1, <-second.Events())
	require.Equal(t, 2, <-second.Events())
}

func TestBusPublishDoesNotBlockOnSlowSubscriber(t *testing.T) {
	// Arrange
	bus := pubsub.NewBus[int]()
	bus.Subscribe() // never reads

	// Act — more events than the buffer holds must not block or panic.
	for range 200 {
		bus.Publish(0)
	}

	// Assert — publish returned, so nothing to observe beyond "did not block".
}

func TestSubscriptionCloseRemovesSubscriber(t *testing.T) {
	// Arrange
	bus := pubsub.NewBus[int]()
	sub := bus.Subscribe()
	sub.Close()

	// Act
	bus.Publish(7)

	// Assert — closed channels receive the zero value immediately.
	require.Equal(t, 0, <-sub.Events())
}

func TestSubscriptionCloseIsIdempotent(t *testing.T) {
	// Arrange
	bus := pubsub.NewBus[int]()
	sub := bus.Subscribe()

	// Act / Assert — second Close must not panic on the closed channel.
	sub.Close()
	sub.Close()
}
