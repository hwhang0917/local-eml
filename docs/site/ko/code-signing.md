# 코드 서명 정책

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).
([SignPath.io](https://about.signpath.io/)가 무료 코드 서명을, [SignPath Foundation](https://signpath.org/)이 인증서를 제공합니다.)

Local Eml은 Windows 프로그램 `local-eml-windows-amd64.exe`와 `local-eml-windows-arm64.exe`에 서명하기 위해 SignPath Foundation 프로그램에 신청했습니다. 서명을 시작하기 전에 나온 릴리스는 서명되어 있지 않습니다.

## 릴리스에 서명하는 방법

- 모든 Windows 프로그램은 서명된 버전 태그가 올라오면 GitHub 서버에서 [GitHub Actions](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml)로 이 저장소의 소스에서 빌드됩니다.
- 이렇게 Local Eml 자체 소스에서 빌드된 프로그램만 서명합니다. 다른 곳에서 빌드된 것은 서명하지 않습니다.
- 서명 요청은 릴리스를 공개하기 전에 하나하나 직접 승인합니다.

## 팀 역할

Local Eml은 관리자가 한 명이며, 모든 역할을 맡고 있습니다.

| 역할 | 담당 |
|---|---|
| 커미터, 리뷰어 | [hwhang0917](https://github.com/hwhang0917) |
| 승인자 | [hwhang0917](https://github.com/hwhang0917) |

외부 기여는 풀 리퀘스트로 받으며, 병합하기 전에 리뷰합니다.

## 개인정보 처리방침

이 프로그램은 사용자나 설치·운영하는 사람이 직접 요청하지 않는 한 어떤 정보도 다른 네트워크 시스템으로 보내지 않습니다.

Local Eml은 메일 서버, 버킷, 직접 불러오기로 한 외부 이미지처럼 사용자가 설정하거나 요청한 곳과, 업데이트 확인을 위한 GitHub에만 연결하며, 업데이트 확인은 끌 수 있습니다. 연결할 수 있는 곳은 [네트워크 연결](./network)에 모두 나와 있고, **오프라인 모드**를 켜면 모두 막힙니다. 무엇을 어디에 저장하는지는 [개인정보와 데이터](./privacy)를 보세요.
