package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ECSKeyPair describes an Alibaba Cloud ECS SSH key pair.
type ECSKeyPair struct {
	Name            string `json:"name"`
	Fingerprint     string `json:"fingerprint"`
	ResourceGroupID string `json:"resourceGroupId,omitempty"`
	CreationTime    string `json:"creationTime,omitempty"`
}

// ECSImage describes a custom (self-owned) Alibaba Cloud ECS image.
type ECSImage struct {
	ImageID      string `json:"imageId"`
	ImageName    string `json:"imageName"`
	Description  string `json:"description,omitempty"`
	Status       string `json:"status"`
	Progress     string `json:"progress,omitempty"`
	SizeGiB      int    `json:"sizeGib"`
	OSName       string `json:"osName,omitempty"`
	Architecture string `json:"architecture,omitempty"`
	CreationTime string `json:"creationTime,omitempty"`
	IsSelfShared bool   `json:"isSelfShared,omitempty"`
}

// ModifyInstanceSpec is retained for existing callers where zero means omitted.
func (s *Service) ModifyInstanceSpec(ctx context.Context, region, instanceID, instanceType string, bandwidthOut int) error {
	if bandwidthOut == 0 {
		return s.ChangeInstanceSpec(ctx, region, instanceID, instanceType, nil)
	}
	return s.ChangeInstanceSpec(ctx, region, instanceID, instanceType, &bandwidthOut)
}

func (s *Service) ChangeInstanceSpec(ctx context.Context, region, instanceID, instanceType string, bandwidthOut *int) error {
	id := strings.TrimSpace(instanceID)
	spec := strings.TrimSpace(instanceType)
	if id == "" {
		return fmt.Errorf("缺少实例 ID")
	}
	if (spec == "") == (bandwidthOut == nil) {
		return fmt.Errorf("每次只能修改实例规格或公网带宽其中一项")
	}
	if bandwidthOut != nil && (*bandwidthOut < 0 || *bandwidthOut > 100) {
		return fmt.Errorf("该接口的出带宽范围为 0–100 Mbps")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	params := map[string]string{
		"RegionId":    strings.TrimSpace(region),
		"InstanceId":  id,
		"ClientToken": sanitizeClientToken("spec-" + nonce()),
	}
	if spec != "" {
		params["InstanceType"] = spec
	}
	if bandwidthOut != nil {
		params["InternetMaxBandwidthOut"] = strconv.Itoa(*bandwidthOut)
	}
	_, err = ecs.Call(ctx, "ModifyInstanceSpec", params)
	return err
}

// ResizeDisk expands an ECS cloud disk online or offline and returns OrderId
// when returned by Alibaba Cloud.
func (s *Service) ResizeDisk(ctx context.Context, region, diskID string, newSizeGiB int, resizeType string) (string, error) {
	id := strings.TrimSpace(diskID)
	if id == "" {
		return "", fmt.Errorf("缺少云盘 ID")
	}
	if newSizeGiB < 1 || newSizeGiB > 65536 {
		return "", fmt.Errorf("云盘扩容目标容量必须在 1–65536 GiB 之间")
	}
	rt := strings.ToLower(strings.TrimSpace(resizeType))
	if rt == "" {
		rt = "online"
	}
	if rt != "online" && rt != "offline" {
		return "", fmt.Errorf("不支持的云盘扩容方式 %q（仅支持 online 或 offline）", resizeType)
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	res, err := ecs.Call(ctx, "ResizeDisk", map[string]string{
		"RegionId":    strings.TrimSpace(region),
		"DiskId":      id,
		"NewSize":     strconv.Itoa(newSizeGiB),
		"Type":        rt,
		"ClientToken": sanitizeClientToken("rdisk-" + nonce()),
	})
	if err != nil {
		return "", err
	}
	return idStringValue(res["OrderId"]), nil
}

// DescribeKeyPairs lists SSH key pairs in the specified region (paginated).
func (s *Service) DescribeKeyPairs(ctx context.Context, region string) ([]ECSKeyPair, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	trimmedRegion := strings.TrimSpace(region)
	const pageSize = 50
	out := make([]ECSKeyPair, 0)
	for page := 1; page <= 20; page++ {
		res, err := ecs.Call(ctx, "DescribeKeyPairs", map[string]string{
			"RegionId":   trimmedRegion,
			"PageNumber": strconv.Itoa(page),
			"PageSize":   strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(res, "KeyPairs.KeyPair")
		for _, row := range rows {
			name := firstString(row, "KeyPairName")
			if name == "" {
				continue
			}
			out = append(out, ECSKeyPair{
				Name:            name,
				Fingerprint:     firstString(row, "KeyPairFingerPrint"),
				ResourceGroupID: firstString(row, "ResourceGroupId"),
				CreationTime:    normalizeAliyunTime(firstString(row, "CreationTime")),
			})
		}
		total := intValue(res["TotalCount"])
		if len(rows) < pageSize || (total > 0 && len(out) >= total) {
			break
		}
	}
	return out, nil
}

func validateECSResourceName(name, label string) (string, error) {
	clean := strings.TrimSpace(name)
	runes := []rune(clean)
	if len(runes) < 2 || len(runes) > 128 {
		return "", fmt.Errorf("%s长度需在 2–128 字符之间", label)
	}
	low := strings.ToLower(clean)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return "", fmt.Errorf("%s不能以 http:// 或 https:// 开头", label)
	}
	return clean, nil
}

// CreateKeyPair creates a new ECS SSH key pair and returns its metadata along
// with the one-time PrivateKeyBody (never logged).
func (s *Service) CreateKeyPair(ctx context.Context, region, name string) (*ECSKeyPair, string, error) {
	cleanName, err := validateECSResourceName(name, "密钥对名称")
	if err != nil {
		return nil, "", err
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, "", err
	}
	res, err := ecs.Call(ctx, "CreateKeyPair", map[string]string{
		"RegionId":    strings.TrimSpace(region),
		"KeyPairName": cleanName,
	})
	if err != nil {
		return nil, "", err
	}
	kpName := firstString(res, "KeyPairName")
	if kpName == "" {
		kpName = cleanName
	}
	pair := &ECSKeyPair{
		Name:            kpName,
		Fingerprint:     firstString(res, "KeyPairFingerPrint"),
		ResourceGroupID: firstString(res, "ResourceGroupId"),
	}
	privateKeyBody := stringValue(res["PrivateKeyBody"])
	return pair, privateKeyBody, nil
}

// ImportKeyPair imports an existing SSH public key into ECS.
func (s *Service) ImportKeyPair(ctx context.Context, region, name, publicKeyBody string) (*ECSKeyPair, error) {
	cleanName, err := validateECSResourceName(name, "密钥对名称")
	if err != nil {
		return nil, err
	}
	pub := strings.TrimSpace(publicKeyBody)
	if pub == "" {
		return nil, fmt.Errorf("缺少 SSH 公钥内容 PublicKeyBody")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	res, err := ecs.Call(ctx, "ImportKeyPair", map[string]string{
		"RegionId":      strings.TrimSpace(region),
		"KeyPairName":   cleanName,
		"PublicKeyBody": pub,
	})
	if err != nil {
		return nil, err
	}
	kpName := firstString(res, "KeyPairName")
	if kpName == "" {
		kpName = cleanName
	}
	return &ECSKeyPair{
		Name:            kpName,
		Fingerprint:     firstString(res, "KeyPairFingerPrint"),
		ResourceGroupID: firstString(res, "ResourceGroupId"),
	}, nil
}

// AttachKeyPair binds an SSH key pair to one or more ECS instances.
func (s *Service) AttachKeyPair(ctx context.Context, region, name string, instanceIDs []string) error {
	return s.mutateKeyPairBinding(ctx, "AttachKeyPair", region, name, instanceIDs)
}

// DetachKeyPair unbinds an SSH key pair from one or more ECS instances.
func (s *Service) DetachKeyPair(ctx context.Context, region, name string, instanceIDs []string) error {
	return s.mutateKeyPairBinding(ctx, "DetachKeyPair", region, name, instanceIDs)
}

func (s *Service) mutateKeyPairBinding(ctx context.Context, action, region, name string, instanceIDs []string) error {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return fmt.Errorf("缺少密钥对名称")
	}
	ids := dedupeNonEmptyStrings(instanceIDs)
	if len(ids) == 0 {
		return fmt.Errorf("缺少目标实例 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	trimmedRegion := strings.TrimSpace(region)
	for start := 0; start < len(ids); start += 100 {
		end := start + 100
		if end > len(ids) {
			end = len(ids)
		}
		idsJSON, _ := json.Marshal(ids[start:end])
		res, err := ecs.Call(ctx, action, map[string]string{
			"RegionId":    trimmedRegion,
			"KeyPairName": cleanName,
			"InstanceIds": string(idsJSON),
		})
		if err != nil {
			return err
		}
		if failCount := intValue(res["FailCount"]); failCount > 0 {
			var reasons []string
			for _, row := range mapsAt(res, "Results.Result") {
				if rawSucc, exists := row["Success"]; exists && boolField(rawSucc) {
					continue
				}
				code := firstString(row, "Code")
				if code == "200" {
					continue
				}
				inst := firstString(row, "InstanceId")
				msg := firstString(row, "Message")
				if inst != "" || code != "" || msg != "" {
					reasons = append(reasons, strings.TrimSpace(fmt.Sprintf("%s %s %s", inst, code, msg)))
				}
			}
			if len(reasons) > 0 {
				return fmt.Errorf("%s 部分实例失败: %s", action, strings.Join(reasons, "; "))
			}
			return fmt.Errorf("%s 失败（FailCount=%d）", action, failCount)
		}
	}
	return nil
}

// DescribeSelfImages lists custom (ImageOwnerAlias=self) ECS images in a region.
func (s *Service) DescribeSelfImages(ctx context.Context, region string) ([]ECSImage, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	trimmedRegion := strings.TrimSpace(region)
	const pageSize = 100
	out := make([]ECSImage, 0)
	for page := 1; page <= 20; page++ {
		res, err := ecs.Call(ctx, "DescribeImages", map[string]string{
			"RegionId":        trimmedRegion,
			"ImageOwnerAlias": "self",
			"Status":          "Available,Creating,Waiting,CreateFailed",
			"PageNumber":      strconv.Itoa(page),
			"PageSize":        strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(res, "Images.Image")
		for _, row := range rows {
			id := firstString(row, "ImageId")
			if id == "" {
				continue
			}
			out = append(out, ECSImage{
				ImageID:      id,
				ImageName:    firstString(row, "ImageName"),
				Description:  firstString(row, "Description"),
				Status:       firstString(row, "Status"),
				Progress:     firstString(row, "Progress"),
				SizeGiB:      intValue(row["Size"]),
				OSName:       firstString(row, "OSName", "OSNameEn"),
				Architecture: firstString(row, "Architecture"),
				CreationTime: normalizeAliyunTime(firstString(row, "CreationTime")),
				IsSelfShared: boolField(row["IsSelfShared"]),
			})
		}
		total := intValue(res["TotalCount"])
		if len(rows) < pageSize || (total > 0 && len(out) >= total) {
			break
		}
	}
	return out, nil
}

// CreateImage creates a custom ECS image from an instance or snapshot and returns ImageId.
func (s *Service) CreateImage(ctx context.Context, region, instanceID, snapshotID, imageName, description string) (string, error) {
	inst := strings.TrimSpace(instanceID)
	snap := strings.TrimSpace(snapshotID)
	if inst == "" && snap == "" {
		return "", fmt.Errorf("创建自定义镜像必须指定 InstanceId 或 SnapshotId")
	}
	cleanName := strings.TrimSpace(imageName)
	if cleanName != "" {
		var err error
		cleanName, err = validateECSResourceName(cleanName, "镜像名称")
		if err != nil {
			return "", err
		}
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	params := map[string]string{
		"RegionId":    strings.TrimSpace(region),
		"ClientToken": sanitizeClientToken("img-" + nonce()),
	}
	if inst != "" {
		params["InstanceId"] = inst
	}
	if snap != "" {
		params["SnapshotId"] = snap
	}
	if cleanName != "" {
		params["ImageName"] = cleanName
	}
	if desc := strings.TrimSpace(description); desc != "" {
		params["Description"] = desc
	}
	res, err := ecs.Call(ctx, "CreateImage", params)
	if err != nil {
		return "", err
	}
	imgID := firstString(res, "ImageId")
	if imgID == "" {
		return "", fmt.Errorf("创建镜像未返回 ImageId")
	}
	return imgID, nil
}

// CopyImage copies a custom ECS image to destRegion and returns the new ImageId.
func (s *Service) CopyImage(ctx context.Context, region, imageID, destRegion, destName string) (string, error) {
	id := strings.TrimSpace(imageID)
	if id == "" {
		return "", fmt.Errorf("缺少源镜像 ID")
	}
	if err := ValidateRegion(region); err != nil {
		return "", err
	}
	if err := ValidateRegion(destRegion); err != nil {
		return "", err
	}
	cleanDestName := strings.TrimSpace(destName)
	if cleanDestName != "" {
		var err error
		cleanDestName, err = validateECSResourceName(cleanDestName, "目标镜像名称")
		if err != nil {
			return "", err
		}
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	params := map[string]string{
		"RegionId":            strings.TrimSpace(region),
		"ImageId":             id,
		"DestinationRegionId": strings.TrimSpace(destRegion),
		"ClientToken":         sanitizeClientToken("cimg-" + nonce()),
	}
	if cleanDestName != "" {
		params["DestinationImageName"] = cleanDestName
	}
	res, err := ecs.Call(ctx, "CopyImage", params)
	if err != nil {
		return "", err
	}
	newID := firstString(res, "ImageId")
	if newID == "" {
		return "", fmt.Errorf("复制镜像未返回目标 ImageId")
	}
	return newID, nil
}

// DeleteImage deletes a custom ECS image.
func (s *Service) DeleteImage(ctx context.Context, region, imageID string, force bool) error {
	id := strings.TrimSpace(imageID)
	if id == "" {
		return fmt.Errorf("缺少镜像 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "DeleteImage", map[string]string{
		"RegionId": strings.TrimSpace(region),
		"ImageId":  id,
		"Force":    strconv.FormatBool(force),
	})
	return err
}
