package sorter

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/Krzysztofz01/pixel-sorter/pkg/img"
	"github.com/Krzysztofz01/pixel-sorter/pkg/utils"
)

var _ SorterRGBA = (*rgbaSorter)(nil)

type rgbaSorter struct {
	image     *image.RGBA
	maskImage *image.RGBA
	mask      Mask
	logger    SorterLogger
	options   *SorterOptions
}

// Create a new image sorter instance by providing the image to be sorted and optional parameters such as mask image
// logger instance and custom sorter options. This function will return a new sorter instance or a error.
func CreateSorterRGBA(image, mask *image.RGBA, logger SorterLogger, options *SorterOptions) (SorterRGBA, error) {
	if image == nil {
		return nil, fmt.Errorf("sorter: can not create a sorter with the provided nil image")
	}

	if mask != nil && image.Bounds() != mask.Bounds() {
		return nil, fmt.Errorf("sorter: can not create a sorter for a image and mask with bounds that are not matching")
	}

	l := getDiscardSorterLogger()
	if logger != nil {
		l = logger
	}

	o := GetDefaultSorterOptions()
	if options != nil {
		l.Debugf("Running the sorter with specified sorter options.")

		if valid, msg := options.AreValid(); !valid {
			l.Debugf("Sorter options validation failed. Sorter options: %+v", *options)
			return nil, fmt.Errorf("sorter: %s", msg)
		}

		l.Debugf("Sorter options validation passed. Sorter options: %+v", *options)
		o = options
	} else {
		l.Debugf("Running the sorter with default sorter options.")
	}

	return &rgbaSorter{
		image:     image,
		maskImage: mask,
		mask:      nil,
		logger:    l,
		options:   o,
	}, nil
}

func (sorter *rgbaSorter) Sort(sortContext context.Context) (image.Image, error) {
	return sorter.SortRGBA(sortContext)
}

func (sorter *rgbaSorter) SortRGBA(sortContext context.Context) (*image.RGBA, error) {
	var (
		srcImageRgba    *image.RGBA
		srcImageBounds  image.Rectangle
		maskImage       *image.RGBA
		sortingExecTime time.Time = time.Now()
		err             error     = nil
	)

	ctx, cancel := context.WithCancel(sortContext)
	defer cancel()

	if sorter.options.Scale != 1.0 {
		scalingExecTime := time.Now()

		if srcImageRgba, err = utils.Scale(sorter.image, sorter.options.Scale); err != nil {
			return nil, fmt.Errorf("sorter: failed to scale the target image: %w", err)
		}

		srcImageBounds = srcImageRgba.Bounds()

		if sorter.maskImage != nil {
			if maskImage, err = utils.Scale(sorter.maskImage, sorter.options.Scale); err != nil {
				return nil, fmt.Errorf("sorter: failed to scale the target image mask: %w", err)
			}
		}

		sorter.logger.Debugf("Input images scaling took: %s", time.Since(scalingExecTime))
	} else {
		srcImageRgba = utils.CopyRGBA(sorter.image)
		srcImageBounds = srcImageRgba.Bounds()
		maskImage = sorter.maskImage
	}

	if sorter.options.Angle != 0 {
		if srcImageRgba, err = utils.Rotate(srcImageRgba, sorter.options.Angle); err != nil {
			return nil, fmt.Errorf("sorter: failed to rotate the image: %w", err)
		}

		if maskImage != nil {
			if maskImage, err = utils.Rotate(maskImage, sorter.options.Angle); err != nil {
				return nil, fmt.Errorf("sorter: failed to rotate the mask image: %w", err)
			}
		}
	}

	if sorter.options.IntervalDeterminant == SplitByEdgeDetection {
		edgeDetectionExecTime := time.Now()

		if maskImageNRGBA, err := img.PerformEdgeDetection(utils.ToNRGBA(srcImageRgba), false, true); err != nil {
			return nil, fmt.Errorf("sorter: failed to perform the edge detection on the provided image: %w", err)
		} else {
			maskImage = utils.ToRGBA(maskImageNRGBA)
		}

		sorter.logger.Debugf("Edge detection took: %s.", time.Since(edgeDetectionExecTime))
	}

	if maskImage != nil {
		maskExecTime := time.Now()
		if sorter.mask, err = CreateMaskFromRgba(maskImage); err != nil {
			return nil, fmt.Errorf("sorter: failed to create a new mask instance: %w", err)
		}

		sorter.logger.Debugf("Mask parsing took: %s.", time.Since(maskExecTime))
	} else {
		sorter.mask = CreateEmptyMask()
	}

	dstImageRgba := utils.CopyRGBA(srcImageRgba)

	if err = performSortingCycles(srcImageRgba, dstImageRgba, sorter.mask, sorter.options, ctx); err != nil {
		return nil, fmt.Errorf("sorter: failed to sort the image: %w", err)
	}

	if sorter.options.Angle != 0 {
		dstImageRgba, err = utils.Rotate(dstImageRgba, -sorter.options.Angle)
		if err != nil {
			return nil, fmt.Errorf("sorter: failed to rotate back the image: %w", err)
		}

		dstImageRgba, err = utils.Trim(dstImageRgba, srcImageBounds)
		if err != nil {
			return nil, fmt.Errorf("sorter: failed to trim the original image: %w", err)
		}
	}

	switch sorter.options.Blending {
	case BlendingLighten:
		{
			if dstImageRgba, err = utils.BlendImagesRGBA(sorter.image, dstImageRgba, utils.LightenOnly); err != nil {
				return nil, fmt.Errorf("sorter: failed to perform the image lighten blending: %w", err)
			}
		}
	case BlendingDarken:
		{
			if dstImageRgba, err = utils.BlendImagesRGBA(sorter.image, dstImageRgba, utils.DarkenOnly); err != nil {
				return nil, fmt.Errorf("sorter: failed to perform the image lighten blending: %w", err)
			}
		}
	case BlendingNone:
		break
	default:
		return nil, fmt.Errorf("sorter: unsupported blending mode specified")
	}

	sorter.logger.Debugf("Pixel sorting took: %s.", time.Since(sortingExecTime))
	return dstImageRgba, nil
}
