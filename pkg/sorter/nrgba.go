package sorter

import (
	"context"
	"fmt"
	"image"
	"time"

	"github.com/Krzysztofz01/pixel-sorter/pkg/img"
	"github.com/Krzysztofz01/pixel-sorter/pkg/utils"
)

type nrgbaSorter struct {
	image     *image.NRGBA
	maskImage *image.NRGBA
	mask      Mask
	logger    SorterLogger
	options   *SorterOptions
}

// Create a new image sorter instance by providing the image to be sorted and optional parameters such as mask image
// logger instance and custom sorter options. This function will return a new sorter instance or a error.
//
// Deprectated: Use the CreateSorterNRGBA function instead
func CreateSorter(img, mask image.Image, logger SorterLogger, options *SorterOptions) (Sorter, error) {
	var i *image.NRGBA = nil
	if img != nil {
		i = utils.ToNRGBA(img)
	} else {
		return nil, fmt.Errorf("sorter: can not create a sorter with the provided nil image")
	}

	var m *image.NRGBA = nil
	if mask != nil {
		m = utils.ToNRGBA(mask)
	}

	if m != nil && i.Bounds() != m.Bounds() {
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

	return &nrgbaSorter{
		image:     i,
		maskImage: m,
		mask:      nil,
		logger:    l,
		options:   o,
	}, nil
}

// Create a new image sorter instance by providing the image to be sorted and optional parameters such as mask image
// logger instance and custom sorter options. This function will return a new sorter instance or a error.
func CreateSorterNRGBA(img, mask *image.NRGBA, logger SorterLogger, options *SorterOptions) (Sorter, error) {
	var i *image.RGBA = nil
	if img != nil {
		i = utils.ToRGBA(img)
	}

	var m *image.RGBA = nil
	if mask != nil {
		m = utils.ToRGBA(mask)
	}

	return CreateSorterRGBA(i, m, logger, options)
}

func (sorter *nrgbaSorter) Sort(sortContext context.Context) (image.Image, error) {
	var (
		srcImageNrgba   *image.NRGBA
		srcImageRgba    *image.RGBA
		maskImage       *image.NRGBA
		revertRotation  func(*image.NRGBA) *image.NRGBA
		sortingExecTime time.Time = time.Now()
		err             error     = nil
	)

	ctx, cancel := context.WithCancel(sortContext)
	defer cancel()

	if sorter.options.Scale != 1.0 {
		scalingExecTime := time.Now()

		if srcImageNrgba, err = utils.ScaleImageNrgba(sorter.image, sorter.options.Scale); err != nil {
			return nil, fmt.Errorf("sorter: failed to scale the target image: %w", err)
		}

		if sorter.maskImage != nil {
			if maskImage, err = utils.ScaleImageNrgba(sorter.maskImage, sorter.options.Scale); err != nil {
				return nil, fmt.Errorf("sorter: failed to scale the target image mask: %w", err)
			}
		}

		sorter.logger.Debugf("Input images scaling took: %s", time.Since(scalingExecTime))
	} else {
		srcImageNrgba = sorter.image
		maskImage = sorter.maskImage
	}

	if sorter.options.Angle != 0 {
		srcImageNrgba, revertRotation = utils.RotateImageWithRevertNrgba(srcImageNrgba, sorter.options.Angle)

		if maskImage != nil {
			maskImage = utils.RotateImageNrgba(maskImage, sorter.options.Angle)
		}
	}

	if sorter.options.IntervalDeterminant == SplitByEdgeDetection {
		edgeDetectionExecTime := time.Now()
		maskImage, err = img.PerformEdgeDetection(srcImageNrgba, false, true)
		if err != nil {
			return nil, fmt.Errorf("sorter: failed to perform the edge detection on the provided image: %w", err)
		}

		sorter.logger.Debugf("Edge detection took: %s.", time.Since(edgeDetectionExecTime))
	}

	if maskImage != nil {
		maskExecTime := time.Now()
		if sorter.mask, err = CreateMaskFromNrgba(maskImage); err != nil {
			return nil, fmt.Errorf("sorter: failed to create a new mask instance: %w", err)
		}

		sorter.logger.Debugf("Mask parsing took: %s.", time.Since(maskExecTime))
	} else {
		sorter.mask = CreateEmptyMask()
	}

	srcImageRgba = utils.NrgbaToRgbaImage(srcImageNrgba)
	dstImageRgba := utils.GetImageCopyRgba(srcImageRgba)

	if err = performSortingCycles(srcImageRgba, dstImageRgba, sorter.mask, sorter.options, ctx); err != nil {
		return nil, fmt.Errorf("sorter: failed to sort the image: %w", err)
	}

	dstImageNrgba := utils.RgbaToNrgbaImage(dstImageRgba)
	if sorter.options.Angle != 0 {
		dstImageNrgba = revertRotation(dstImageNrgba)
	}

	switch sorter.options.Blending {
	case BlendingLighten:
		{
			if dstImageNrgba, err = utils.BlendImagesNrgba(sorter.image, dstImageNrgba, utils.LightenOnly); err != nil {
				return nil, fmt.Errorf("sorter: failed to perform the image lighten blending: %w", err)
			}
		}
	case BlendingDarken:
		{
			if dstImageNrgba, err = utils.BlendImagesNrgba(sorter.image, dstImageNrgba, utils.DarkenOnly); err != nil {
				return nil, fmt.Errorf("sorter: failed to perform the image darken blending: %w", err)
			}
		}
	case BlendingNone:
		break
	default:
		return nil, fmt.Errorf("sorter: unsupported blending mode specified")
	}

	sorter.logger.Debugf("Pixel sorting took: %s.", time.Since(sortingExecTime))
	return dstImageNrgba, nil
}
