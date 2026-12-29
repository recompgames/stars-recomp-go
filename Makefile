# The desktop packages do not contain the program Bare, which has code under the LGPL: the game offers to download it.
#
# Every target builds from a clean checkout into dist/, which is not tracked. Nothing here uploads anything. A
# target does not delete a folder that is there from an earlier build: it stops and says so.
#
# make test check-clean    the tests (those that need the original are skipped without STARS_DECOMP and STARS_EXE),
#                          and the check for files that must not be in the repository
# make cover               all tests with both variables set, and what no test runs (docs/COVERAGE.md)
# make desktop-windows     on any system
# make desktop-macos       on a Mac, for both processors
# make desktop-linux       on Linux, for its own processor
# make host-all            starshost and starsmcp for all desktop systems, on any system
# make android-apk         see below

VERSION := $(shell cat VERSION)
NUMBER := $(firstword $(subst -, ,$(VERSION)))
GOBUILD = go build -trimpath -ldflags "-s -w $(1)"
FRESH = @test ! -e $(DIR) || { echo "$(DIR) is there already: delete it to build again"; exit 2; }
PAPERS = LICENSE docs/RELEASE_NOTES.md
HOSTPROGRAMS = ./cmd/starshost ./cmd/starsmcp
HOSTS = windows-amd64 windows-arm64 linux-amd64 linux-arm64 darwin-amd64 darwin-arm64

.PHONY: test cover check-clean icons desktop-windows desktop-linux desktop-macos macos-arm64 macos-amd64 host-all $(HOSTS:%=host-%)

test:
	go build ./...
	go vet ./...
	test -z "$$(gofmt -l .)"
	go test ./...

check-clean:
	sh tools/check_clean.sh

# -count=1: a cached result keeps the line numbers of packages that have changed since.
cover:
	@test -n "$$STARS_DECOMP" -a -n "$$STARS_EXE" || { echo "set STARS_DECOMP and STARS_EXE"; exit 2; }
	mkdir -p dist
	STARS_GOLDEN_GAMES=1 go test -count=1 -coverpkg=./... -coverprofile=dist/cover.out ./...
	go run ./tools/coverage dist/cover.out docs/COVERAGE.md

icons:
	go run ./tools/icon dist/icons

# A window program without a console. Go takes the icon from the .syso file, which is not tracked.
desktop-windows: DIR = dist/stars-$(VERSION)-windows-amd64
desktop-windows: icons
	$(FRESH)
	mkdir -p $(DIR)
	go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico dist/icons/stars.ico -o cmd/stars/icon_windows_amd64.syso
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(call GOBUILD,-H=windowsgui) -o $(DIR)/stars.exe ./cmd/stars
	go run ./tools/fetch_bare.go -without-program -host win32-x64 -out $(DIR)/bare
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 sh tools/notices.sh ./cmd/stars > $(DIR)/THIRD_PARTY_LICENSES
	cat $(DIR)/bare/THIRD_PARTY_LICENSES >> $(DIR)/THIRD_PARTY_LICENSES
	cp $(PAPERS) $(DIR)
	cd dist && zip -qr $(notdir $(DIR)).zip $(notdir $(DIR))

# There is no bare runtime for Linux on arm64: that archive plays in the local network only.
desktop-linux: DIR = dist/stars-$(VERSION)-linux-$(shell go env GOARCH)
desktop-linux: icons
	@test "$$(uname -s)" = Linux || { echo "desktop-linux needs Linux, because the window library is written in C there"; exit 2; }
	$(FRESH)
	mkdir -p $(DIR)
	CGO_ENABLED=1 $(call GOBUILD) -o $(DIR)/stars ./cmd/stars
	if [ "$$(go env GOARCH)" = amd64 ]; then go run ./tools/fetch_bare.go -without-program -host linux-x64 -out $(DIR)/bare; fi
	sh tools/notices.sh ./cmd/stars > $(DIR)/THIRD_PARTY_LICENSES
	if [ -d $(DIR)/bare ]; then cat $(DIR)/bare/THIRD_PARTY_LICENSES >> $(DIR)/THIRD_PARTY_LICENSES; fi
	cp $(PAPERS) packaging/stars.desktop dist/icons/stars.png $(DIR)
	tar -C dist -czf $(DIR).tar.gz $(notdir $(DIR))

desktop-macos: macos-arm64 macos-amd64

macos-arm64: BARE = darwin-arm64
macos-amd64: BARE = darwin-x64
macos-arm64 macos-amd64: DIR = dist/stars-$(VERSION)-$@
macos-arm64 macos-amd64: IN = $(DIR)/Stars.app/Contents
macos-arm64 macos-amd64: macos-%: icons
	$(FRESH)
	mkdir -p $(IN)/MacOS $(IN)/Resources
	GOOS=darwin GOARCH=$* CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0 $(call GOBUILD) -o $(IN)/MacOS/stars ./cmd/stars
	go run ./tools/fetch_bare.go -without-program -host $(BARE) -out $(IN)/Resources/bare
# The program looks beside itself, but a signed bundle may have only programs there.
	ln -s ../Resources/bare $(IN)/MacOS/bare
	sed -e 's/@VERSION@/$(VERSION)/' -e 's/@NUMBER@/$(NUMBER)/' packaging/Info.plist > $(IN)/Info.plist
	cp dist/icons/stars.icns $(IN)/Resources
	GOOS=darwin GOARCH=$* CGO_ENABLED=1 sh tools/notices.sh ./cmd/stars > $(DIR)/THIRD_PARTY_LICENSES
	cat $(IN)/Resources/bare/THIRD_PARTY_LICENSES >> $(DIR)/THIRD_PARTY_LICENSES
	cp $(PAPERS) docs/AGENTS_MCP.md $(DIR)
# Without an identity of Apple: the player has to allow the first start.
	codesign --force --sign - $(DIR)/Stars.app
	codesign --verify --strict $(DIR)/Stars.app
	cd dist && zip -qry $(notdir $(DIR)).zip $(notdir $(DIR))

host-all: $(HOSTS:%=host-%)

$(HOSTS:%=host-%): DIR = dist/stars$(@:host-%=host-$(VERSION)-%)
$(HOSTS:%=host-%): TARGET = GOOS=$(word 2,$(subst -, ,$@)) GOARCH=$(word 3,$(subst -, ,$@)) CGO_ENABLED=0
$(HOSTS:%=host-%):
	$(FRESH)
	mkdir -p $(DIR)
	$(TARGET) $(call GOBUILD) -o $(DIR)/ $(HOSTPROGRAMS)
	$(TARGET) sh tools/notices.sh $(HOSTPROGRAMS) > $(DIR)/THIRD_PARTY_LICENSES
	cp $(PAPERS) docs/AGENTS_MCP.md $(DIR)
	cd dist && zip -qr $(notdir $(DIR)).zip $(notdir $(DIR))

# Builds of the Android app.
#
# ANDROID_HOME names the Android SDK, ANDROID_NDK_HOME an NDK in it (tried with 28.2), JAVA_HOME a JDK 17.
# The first build downloads Bare Kit (400 MB, checked by its checksum). With
# BARE_KIT_ZIP=<file> a copy of it that is there already is used.

EBITENMOBILE = go run github.com/hajimehoshi/ebiten/v2/cmd/ebitenmobile@v2.10.7
ANDROID = mobile/android
ABIS = arm64-v8a armeabi-v7a x86_64
NOTICES = $(ANDROID)/app/src/main/assets/THIRD_PARTY_LICENSES

.PHONY: android-aar android-apk

# All three ABIs that Bare Kit has. 29 is the least API level because of it.
android-aar:
	mkdir -p $(ANDROID)/app/libs
	$(EBITENMOBILE) bind -target android/arm64,android/arm,android/amd64 -androidapi 29 \
		-ldflags "-s -w" -trimpath -javapkg tech.recompgames.starsrecomp -o $(ANDROID)/app/libs/stars.aar ./mobile
# Go keeps the folder of this repository in the build information, also with -trimpath: put a name of the same length in its place.
	rm -rf $(ANDROID)/app/build/aar && mkdir -p $(ANDROID)/app/build/aar
	cd $(ANDROID)/app/build/aar && unzip -q ../../libs/stars.aar 'jni/*' && \
		find jni -name '*.so' -exec env LC_ALL=C DIR="$(CURDIR)" perl -0777 -pi -e 's/\Q$$ENV{DIR}\E/"." . "_" x (length($$ENV{DIR}) - 1)/ge' {} + && \
		! grep -rqF "$(CURDIR)" jni && zip -qr ../../libs/stars.aar jni

# A debug APK for each processor.
android-apk: APK = dist/stars-$(VERSION)-android
android-apk:
	@test -z "$$(ls $(APK)-*.apk 2> /dev/null)" || { echo "$(APK)-*.apk are there already: delete them to build again"; exit 2; }
	$(MAKE) android-aar
# Gradle leaves a hole in an old package where a library was replaced.
	rm -f $(ANDROID)/app/build/outputs/apk/debug/*.apk
# The licence texts go into the packages, and a copy beside them.
	rm -f $(NOTICES)
	cd $(ANDROID) && ./gradlew --console=plain $(if $(BARE_KIT_ZIP),-PbareKitZip=$(abspath $(BARE_KIT_ZIP))) libraryLicenses
	GOOS=android GOARCH=arm64 CGO_ENABLED=1 sh tools/notices.sh ./mobile > $(NOTICES).new
	printf '\n==== network program ====\n\n' >> $(NOTICES).new
	cat netplay/worklet/THIRD_PARTY_LICENSES $(ANDROID)/app/build/libraries.txt >> $(NOTICES).new
	mv $(NOTICES).new $(NOTICES)
	cd $(ANDROID) && ./gradlew --console=plain $(if $(BARE_KIT_ZIP),-PbareKitZip=$(abspath $(BARE_KIT_ZIP))) assembleDebug
	mkdir -p dist
	for abi in $(ABIS); do cp $(ANDROID)/app/build/outputs/apk/debug/app-$$abi-debug.apk $(APK)-$$abi.apk && \
		unzip -p $(APK)-$$abi.apk assets/THIRD_PARTY_LICENSES | cmp - $(NOTICES) || exit 1; done
	cp $(NOTICES) $(APK)-THIRD_PARTY_LICENSES
