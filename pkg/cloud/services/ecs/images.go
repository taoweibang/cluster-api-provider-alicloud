/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package ecs

import (
	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"
)

// Image describes an ECS image.
type Image struct {
	ID     string
	Name   string
	OSType string
	Status string
}

// DescribeImages returns images matching the given criteria.
func (s *Service) DescribeImages(region, ownerAlias, osType, imageName string) ([]Image, error) {
	s.scope.Info("Describing ECS images", "region", region, "owner", ownerAlias, "osType", osType, "imageName", imageName)

	request := &ecssdk.DescribeImagesRequest{
		RegionId: tea.String(region),
		Status:   tea.String("Available"),
	}

	if ownerAlias != "" {
		request.ImageOwnerAlias = tea.String(ownerAlias)
	}
	if osType != "" {
		request.OSType = tea.String(osType)
	}
	if imageName != "" {
		request.ImageName = tea.String(imageName)
	}

	response, err := s.client.DescribeImages(request)
	if err != nil {
		return nil, errors.Wrap(err, "describing images")
	}

	if response.Body == nil || response.Body.Images == nil {
		return nil, nil
	}

	src := response.Body.Images.Image
	images := make([]Image, 0, len(src))
	for _, img := range src {
		images = append(images, Image{
			ID:     tea.StringValue(img.ImageId),
			Name:   tea.StringValue(img.ImageName),
			OSType: tea.StringValue(img.OSType),
			Status: tea.StringValue(img.Status),
		})
	}

	s.scope.Info("Found images", "count", len(images))
	return images, nil
}
