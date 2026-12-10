package utils

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewErrorTrapShouldCreateNewInstane(t *testing.T) {
	errt := &ErrorTrap{}

	assert.NotNil(t, errt)
	assert.Nil(t, errt.Error())
}

func TestNewErrorTrapShouldTrapFirstErrorOccurence(t *testing.T) {
	err1 := errors.New("sorter: first error")
	err2 := errors.New("sorter: second error")

	errt := &ErrorTrap{}

	assert.NotNil(t, errt)
	assert.Nil(t, errt.Error())
	assert.False(t, errt.IsSet())

	errt.Set(err1)

	assert.True(t, errt.IsSet())

	errt.Set(err2)

	assert.True(t, errt.IsSet())
	assert.Equal(t, err1, errt.Error())
}
