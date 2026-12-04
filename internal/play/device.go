package play

import "strings"

const (
	deviceSDK         = 36
	deviceRelease     = "6.0.1"
	deviceBuildID     = "DSKTOP"
	deviceProduct     = "desktop"
	deviceBrand       = "diy"
	deviceName        = "D001"
	deviceModel       = "DIY_D001"
	deviceFingerprint = "diy/desktop/desktop:6.0/DSKTOP/desktop:user/release-keys"
	deviceABI         = "x86_64"
	vendingVersion    = 84582130
	vendingName       = "45.8.21-31 [0] [PR] 747433787"
	gmsVersion        = 251333035
)

var (
	deviceFeatures = strings.Fields(`
android.hardware.sensor.proximity com.google.android.feature.CONTEXTUAL_SEARCH
com.verizon.hardware.telephony.lte com.google.android.feature.PIXEL_2024_EXPERIENCE
com.verizon.hardware.telephony.ehrpd android.hardware.telephony.ims.singlereg
android.hardware.sensor.accelerometer android.software.controls android.hardware.faketouch
android.software.telecom android.hardware.telephony.subscription
com.google.android.feature.D2D_CABLE_MIGRATION_FEATURE android.hardware.telephony.euicc
android.hardware.usb.accessory android.hardware.telephony.data
android.hardware.sensor.dynamic.head_tracker android.software.backup
android.hardware.touchscreen android.hardware.touchscreen.multitouch android.software.erofs
android.software.print android.software.activities_on_secondary_displays
android.hardware.wifi.rtt com.android.systemui.SUPPORTS_DRAG_ASSISTANT_TO_SPLIT
android.software.device_lock com.google.android.feature.PIXEL_2017_EXPERIENCE
com.google.android.feature.PIXEL_2024_MIDYEAR_EXPERIENCE android.software.voice_recognizers
android.software.picture_in_picture android.hardware.fingerprint
android.hardware.telephony.satellite android.hardware.sensor.gyroscope
android.hardware.audio.low_latency android.software.vulkan.deqp.level
android.software.cant_save_state com.google.android.feature.PIXEL_2018_EXPERIENCE
android.hardware.security.model.compatible android.hardware.telephony.messaging
com.google.android.feature.PIXEL_2019_EXPERIENCE android.hardware.telephony.calling
android.hardware.opengles.aep android.hardware.bluetooth
com.google.android.feature.PIXEL_2023_MIDYEAR_EXPERIENCE android.software.window_magnification
android.hardware.telephony.radio.access android.hardware.camera.autofocus
com.google.android.feature.GOOGLE_BUILD android.hardware.telephony.gsm
android.hardware.telephony.ims android.software.incremental_delivery
android.hardware.se.omapi.ese android.software.opengles.deqp.level
vendor.android.hardware.camera.preview-dis.front
com.google.android.feature.PIXEL_2022_MIDYEAR_EXPERIENCE android.hardware.camera.concurrent
android.hardware.usb.host android.hardware.audio.output android.software.ipsec_tunnel_migration
android.software.verified_boot android.hardware.camera.flash android.hardware.camera.front
android.hardware.sensor.hifi_sensors android.hardware.se.omapi.uicc
android.hardware.strongbox_keystore android.hardware.screen.portrait android.hardware.nfc
com.google.android.feature.TURBO_PRELOAD com.nxp.mifare
com.google.android.feature.PIXEL_2021_MIDYEAR_EXPERIENCE android.hardware.sensor.stepdetector
android.software.home_screen android.hardware.context_hub
vendor.android.hardware.camera.preview-dis.back android.hardware.microphone
android.software.autofill android.software.securely_removes_users
com.google.android.feature.PIXEL_EXPERIENCE android.hardware.bluetooth_le
android.hardware.sensor.compass com.google.android.feature.GOOGLE_FI_BUNDLED
android.hardware.touchscreen.multitouch.jazzhand android.hardware.sensor.barometer
android.software.app_widgets com.google.android.feature.PIXEL_2020_MIDYEAR_EXPERIENCE
android.software.sdksandbox.sdk_install_work_profile android.hardware.telephony.carrierlock
android.software.input_methods android.hardware.sensor.light android.hardware.vulkan.version
android.software.companion_device_setup android.software.device_admin
com.google.android.feature.WELLBEING android.hardware.wifi.passpoint android.hardware.camera
android.software.credentials android.hardware.device_unique_attestation
android.hardware.screen.landscape android.software.device_id_attestation
com.google.android.feature.AER_OPTIMIZED android.hardware.ram.normal
com.google.android.feature.NEXT_GENERATION_ASSISTANT
com.google.android.feature.PIXEL_2019_MIDYEAR_EXPERIENCE android.software.managed_users
android.software.webview android.hardware.sensor.stepcounter
android.hardware.camera.capability.manual_post_processing android.hardware.camera.any
android.hardware.camera.capability.raw android.hardware.vulkan.compute
android.hardware.touchscreen.multitouch.distinct android.hardware.location.network
android.software.cts android.hardware.camera.capability.manual_sensor
android.software.app_enumeration com.google.android.apps.dialer.SUPPORTED
android.hardware.camera.level.full com.google.android.feature.GMS_GAME_SERVICE
android.software.game_service android.hardware.wifi.direct android.software.live_wallpaper
com.google.android.feature.GOOGLE_EXPERIENCE android.software.ipsec_tunnels
com.google.android.feature.EXCHANGE_6_2 com.google.android.feature.DREAMLINER
android.hardware.audio.pro android.hardware.nfc.hcef android.hardware.location.gps
com.google.android.feature.ADAPTIVE_CHARGING android.software.midi android.hardware.nfc.any
android.hardware.nfc.ese android.hardware.nfc.hce android.hardware.hardware_keystore
com.google.android.feature.PIXEL_2020_EXPERIENCE android.hardware.telephony.euicc.mep
android.hardware.wifi android.hardware.location android.hardware.vulkan.level
android.software.virtualization_framework com.google.android.feature.PIXEL_2021_EXPERIENCE
android.hardware.keystore.app_attest_key com.google.android.feature.QUICK_TAP
android.software.wallet_location_based_suggestions android.hardware.wifi.aware
com.google.android.feature.PIXEL_2022_EXPERIENCE android.software.secure_lock_screen
android.hardware.biometrics.face com.google.android.feature.PIXEL_2023_EXPERIENCE
android.hardware.telephony android.software.file_based_encryption`)
	deviceSharedLibs = strings.Fields(`
android.test.base android.test.mock com.vzw.apnlib android.hidl.manager-V1.0-java
com.android.hotwordenrollment.common.util com.google.pixel.camera.services.cameraidremapper
google-ril libedgetpu_client.google.so libOpenCL.so libedgetpu_util.so
android.telephony.satellite com.google.android.camera.experimental2024_system
com.google.pixel.camera.connectivity com.android.omadm.radioconfig android.hidl.base-V1.0-java
com.google.pixel.camera.services.lyricconfigprovider lib_jpg_encoder.so
com.google.android.camera.experimental2024 libOpenCL-pixel.so com.android.location.provider
androidx.window.extensions libedgetpu_dba.google.so com.google.pixel.camera.connectivity.impl
oemrilhook com.google.pixel.camera.services.cameraidremapper.impl android.net.ipsec.ike
com.android.future.usb.accessory com.google.pixel.camera.services.lyricconfigprovider.impl
androidx.camera.extensions.impl android.ext.shared javax.obex com.google.android.gms
lib_aion_buffer.so libgxp.so libedgetpu_tachyon.google.so android.test.runner
com.google.android.dialer.support org.apache.http.legacy com.google.android.camera.extensions
com.google.android.hardwareinfo com.android.cts.ctsshim.shared_library com.android.nfc_extras
com.android.media.remotedisplay com.google.android.camerax.extensions
com.android.mediadrm.signer androidx.window.sidecar`)
	deviceLocales = strings.Fields(`
af af_ZA am am_ET ar ar_EG ar_XB as ast az be bg bg_BG bn bs ca ca_ES cs cs_CZ da da_DK de de_DE
el el_GR en en_AU en_CA en_GB en_IN en_US en_XA en_XC eo es es_419 es_ES es_US et et_EE eu fa
fa_IR fi fi_FI fil fil_PH fr fr_CA fr_FR gl gu he hi hi_IN hr hr_HR hu hu_HU hy ia in in_ID is
it it_IT iw iw_IL ja ja_JP ka kk km kmr kn ko ko_KR ky lo lt lt_LT lv lv_LV mk ml mn mr ms ms_MY
my nb nb_NO ne nl nl_NL or pa pl pl_PL pt pt_BR pt_PT ro ro_RO ru ru_RU sc si sk sk_SK sl sl_SI
so sq sr sr_Latn sr_RS sv sv_SE sw sw_TZ ta te th th_TH tr tr_TR uk uk_UA ur uz vi vi_VN yue
zh_CN zh_HK zh_TW zu zu_ZA`)
)

func deviceConfig(glesIfZero bool) []byte {
	var m pbuf
	m.num(1, 3)
	m.num(2, 2)
	m.num(3, 1)
	m.num(4, 4)
	m.num(5, 0)
	m.num(6, 0)
	m.num(7, 420)
	m.num(8, 0x30002)
	for _, s := range deviceSharedLibs {
		m.str(9, s)
	}
	for _, s := range deviceFeatures {
		m.str(10, s)
	}
	m.str(11, deviceABI)
	m.num(12, 1080)
	m.num(13, 2424)
	for _, s := range deviceLocales {
		m.str(14, s)
	}
	m.num(18, 1080)
	m.num(19, 0)
	m.num(20, 4093796352)
	m.num(21, 4)
	for _, s := range deviceFeatures {
		var f pbuf
		f.str(1, s)
		if glesIfZero {
			f.num(2, 0)
		}
		m.msg(26, f)
	}
	m.num(27, 2)
	m.num(28, 0)
	return m
}
