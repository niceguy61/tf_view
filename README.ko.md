# Terraform AWS Architecture Viewer
[![English](https://img.shields.io/badge/Language-English-334155?style=for-the-badge)](README.md)
[![Korean](https://img.shields.io/badge/Language-한국어-0f766e?style=for-the-badge)](README.ko.md)

Terraform 인프라를 AWS 아키텍처 스타일 맵으로 시각화하고, 모듈/리소스 의존성을 함께 확인하는 도구입니다.

## 주요 기능
- AWS 스타일 중첩 레이아웃: Cloud -> Region -> VPC -> AZ -> Subnet
- Module / Dependency 탭 제공
- Terraform JSON 업로드(`plan.json` / `terraform show -json` 결과) 지원
- Terraform HCL 폴더 스캔 지원
- Node Detail 패널: scope, placement class, AZ, subnet, CIDR 표시

## 스크린샷
초기 화면:
![Terraform AWS Architecture Viewer 초기 화면](docs/app-home.png)

`Scan Folder` 이후:
![Terraform AWS Architecture Viewer 스캔 완료 화면](docs/app-scanned.png)

## 이 도구의 장점
- 경량화된 방식으로 빠르게 구현/적용 가능
- `terraform graph`(DOT/Graphviz)보다 아키텍처/의존성 가독성이 높음
- 유료 모델 없이 사용 가능
- Terraform 폴더를 볼륨으로 그대로 연결해 운영 흐름에 맞게 사용 가능
- 추가 안정화 과정을 거치면 내부 도구로 충분히 실용적

## Docker 실행(권장)
Terraform 폴더를 볼륨으로 마운트해서 바로 스캔합니다.

```powershell
docker rm -f tfview 2>$null
docker run -d --name tfview -p 8090:8090 `
  --mount type=bind,source="D:/원하는/terraform폴더",target=/app/terraform `
  tfview:latest
```

접속: `http://localhost:8090`

## 첫 화면 사용 방법
초기 화면에서 데이터 소스를 선택합니다.
1. `Scan Folder` 클릭 (기본 경로 `/app/terraform`, 필요 시 경로 직접 입력)
2. 또는 Terraform JSON 파일 업로드

## 파일 업로드 워크플로우 (`terraform plan` -> JSON)
폴더 스캔 대신 파일 업로드를 쓰려면:

```powershell
terraform plan -out plan.out
terraform show -json plan.out > plan.json
```

생성된 `plan.json` 파일을 첫 화면에서 업로드하면 됩니다.

## API 엔드포인트
- `POST /api/v1/upload`
- `POST /api/v1/scan?dir=<path>`
- `GET /api/v1/graph?sessionId=<id>`
- `GET /api/v1/modules?sessionId=<id>`
- `GET /api/v1/modules/{moduleId}/graph?sessionId=<id>`
- `GET /api/v1/dependencies?sessionId=<id>&nodeId=<id>&direction=downstream&depth=2`

## 로컬 실행
```powershell
go run ./cmd/server
```

환경 변수:
- `PORT` (기본값: `8090`)
- `TERRAFORM_DIR` (기본값: `/app/terraform`)

## 기여
PR 환영합니다. 파서 정확도, 레이아웃 품질, UX 개선 아이디어가 있다면 자유롭게 Pull Request를 열어주세요.

## Acknowledgements
- 이 프로젝트는 OpenAI Codex를 활용해 개발되었습니다.
- AWS 아이콘 및 아키텍처 참조: https://aws.amazon.com/ko/architecture/icons/
