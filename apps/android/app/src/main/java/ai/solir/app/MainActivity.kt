package ai.solir.app

import android.annotation.SuppressLint
import android.os.Bundle
import android.view.HapticFeedbackConstants
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.fragment.app.FragmentActivity
import androidx.webkit.WebMessageCompat
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import java.io.ByteArrayInputStream
import java.util.concurrent.ConcurrentHashMap

// Research Blueprint §4.3 & §5.3:
// Android Thin Native Shell = Jetpack Compose Native Chrome + Predictive Back + IME avoidance
// + Material 3 ModalBottomSheet (INV-09) + BiometricPrompt + AndroidKeyStore
// + System WebView with WebViewAssetLoader & WebMessageCompat.TYPE_ARRAY_BUFFER binary bridge.
private val VellumPaper = Color(0xFFF7F3EC)
private val WarmCharcoal = Color(0xFF131314)
private val LightInk = Color(0xFF161513)
private val DarkInk = Color(0xFFF2F2F3)
private val MutedInk = Color(0xFF9A9AA0)
private val TerracottaLight = Color(0xFF161513)
private val TerracottaDark = Color(0xFFF4F4F5)
private val SecurityDanger = Color(0xFFEF4444)

data class AndroidPendingApproval(
    val id: String,
    val summary: String,
    val impactScope: String,
)

class MainActivity : FragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val vault = SolirKeystoreVault(applicationContext)
        setContent {
            SolirAndroidApp(activity = this, vault = vault)
        }
    }
}

private class SolirBridgeInterface(
    private val vault: SolirKeystoreVault,
    private val i18n: SolirAndroidI18nStore,
    private val onOpenSecurityModal: (AndroidPendingApproval) -> Unit,
    private val onHaptic: () -> Unit,
) {
    @JavascriptInterface
    fun openSecurityModal(approvalId: String, summary: String, impactScope: String) {
        onOpenSecurityModal(
            AndroidPendingApproval(
                id = approvalId,
                summary = summary.ifBlank { i18n.t(SolirTextKey.APPROVAL_DEFAULT_SUMMARY) },
                impactScope = impactScope.ifBlank { i18n.t(SolirTextKey.APPROVAL_DEFAULT_SCOPE) },
            ),
        )
    }

    @JavascriptInterface
    fun triggerHaptic() {
        onHaptic()
    }

    @JavascriptInterface
    fun setSecret(key: String, value: String) {
        vault.setSecret(key, value)
    }

    @JavascriptInterface
    fun hasSecret(key: String): Boolean = vault.hasKey(key)

    @JavascriptInterface
    fun deleteSecret(key: String) {
        vault.deleteSecret(key)
    }
}

private class SolirComponentBridgeInterface(
    private val onBridgeMessage: (String) -> Unit,
) {
    @JavascriptInterface
    fun postMessage(json: String) {
        onBridgeMessage(json)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun SolirAndroidApp(
    activity: FragmentActivity,
    vault: SolirKeystoreVault,
    uniffiAdapter: SolirUniFFIKotlinAdapter? = null,
    daemonUrl: String = "http://127.0.0.1:18790",
) {
    val dark = isSystemInDarkTheme()
    val paper = if (dark) WarmCharcoal else VellumPaper
    val ink = if (dark) DarkInk else LightInk
    val accent = if (dark) TerracottaDark else TerracottaLight
    val view = LocalView.current

    val i18n = remember { SolirAndroidI18nStore(uniffi = uniffiAdapter) }
    var pendingApproval by remember { mutableStateOf<AndroidPendingApproval?>(null) }
    var webViewRef by remember { mutableStateOf<WebView?>(null) }
    val binaryHandles = remember { ConcurrentHashMap<String, ByteArray>() }

    // Predictive Back native gesture integration
    BackHandler(enabled = webViewRef?.canGoBack() == true) {
        webViewRef?.goBack()
    }

    fun dispatchDecisionToWebView(approvalId: String, decision: String) {
        val js = """
            window.dispatchEvent(new CustomEvent('solir:approval-decided', {
              detail: { approvalId: ${org.json.JSONObject.quote(approvalId)}, decision: ${org.json.JSONObject.quote(decision)}, biometricVerified: true }
            }));
        """.trimIndent()
        webViewRef?.evaluateJavascript(js, null)
    }

    Surface(modifier = Modifier.fillMaxSize(), color = paper) {
        AndroidView(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .imePadding(),
            factory = { context ->
                val assetLoader = WebViewAssetLoader.Builder()
                    .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(context))
                    .build()

                WebView(context).apply {
                    settings.javaScriptEnabled = true
                    settings.domStorageEnabled = true

                    addJavascriptInterface(
                        SolirBridgeInterface(
                            vault = vault,
                            i18n = i18n,
                            onOpenSecurityModal = { req -> post { pendingApproval = req } },
                            onHaptic = { post { view.performHapticFeedback(HapticFeedbackConstants.CONFIRM) } },
                        ),
                        "solirNativeBridge",
                    )

                    addJavascriptInterface(
                        SolirComponentBridgeInterface { json ->
                            post { i18n.applySyncJson(json) }
                        },
                        "solirComponentBridge",
                    )

                    // Raw Binary Channel: WebMessageCompat.TYPE_ARRAY_BUFFER (zero JSON/Base64 per Research §5.3)
                    if (WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER) &&
                        WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_ARRAY_BUFFER)
                    ) {
                        WebViewCompat.addWebMessageListener(
                            this,
                            "solirBinaryChannel",
                            setOf("*"),
                        ) { _, message, _, _, replyProxy ->
                            if (message.type == WebMessageCompat.TYPE_ARRAY_BUFFER) {
                                val bytes = message.arrayBuffer
                                val handle = "solir://handles/bin-${bytes.size}"
                                binaryHandles[handle] = bytes
                                replyProxy.postMessage(handle.toByteArray(Charsets.UTF_8))
                            }
                        }
                    }

                    webViewClient = object : WebViewClient() {
                        override fun shouldInterceptRequest(
                            view: WebView?,
                            request: WebResourceRequest?,
                        ): WebResourceResponse? {
                            val url = request?.url ?: return null
                            val uri = url.toString()
                            if (uri.startsWith("solir://health")) {
                                val body = """{"status":"ok","product":"Solir","host":"android-webview","rawBinaryChannel":true}"""
                                return WebResourceResponse(
                                    "application/json",
                                    "utf-8",
                                    ByteArrayInputStream(body.toByteArray()),
                                )
                            }
                            binaryHandles[uri]?.let { cached ->
                                return WebResourceResponse(
                                    "application/octet-stream",
                                    null,
                                    ByteArrayInputStream(cached),
                                )
                            }
                            return assetLoader.shouldInterceptRequest(url)
                                ?: super.shouldInterceptRequest(view, request)
                        }
                    }
                    loadUrl(daemonUrl)
                    webViewRef = this
                }
            },
        )
    }

    val approval = pendingApproval
    if (approval != null) {
        // Layer 2 Native Material 3 ModalBottomSheet SecuritySurface (INV-09)
        ModalBottomSheet(
            onDismissRequest = { pendingApproval = null },
            containerColor = paper,
            contentColor = ink,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = i18n.t(SolirTextKey.APPROVAL_TITLE),
                    style = MaterialTheme.typography.titleMedium,
                    color = SecurityDanger,
                    fontFamily = FontFamily.SansSerif,
                )
                Text(text = approval.summary, color = ink, fontFamily = FontFamily.SansSerif)
                Text(
                    text = "${i18n.t(SolirTextKey.APPROVAL_APPROVAL_ID_LABEL)}: ${approval.id}\n" +
                        "${i18n.t(SolirTextKey.APPROVAL_IMPACT_SCOPE_LABEL)}: ${approval.impactScope}\n" +
                        i18n.t(SolirTextKey.APPROVAL_DESCRIPTION),
                    color = MutedInk,
                    style = MaterialTheme.typography.bodySmall,
                    fontFamily = FontFamily.SansSerif,
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    OutlinedButton(
                        onClick = {
                            dispatchDecisionToWebView(approval.id, "rejected")
                            pendingApproval = null
                        },
                        modifier = Modifier.weight(1f),
                    ) { Text(i18n.t(SolirTextKey.APPROVAL_REJECT_BUTTON)) }

                    Button(
                        onClick = {
                            SolirBiometricGate.authenticate(
                                activity = activity,
                                title = i18n.t(SolirTextKey.APPROVAL_BIOMETRIC_TITLE),
                                subtitle = i18n.t(
                                    SolirTextKey.APPROVAL_BIOMETRIC_REASON,
                                    mapOf("id" to approval.id),
                                ),
                            ) { ok ->
                                if (ok) {
                                    view.performHapticFeedback(HapticFeedbackConstants.CONFIRM)
                                    dispatchDecisionToWebView(approval.id, "approved")
                                    pendingApproval = null
                                }
                            }
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = accent),
                        modifier = Modifier.weight(1f),
                    ) { Text(i18n.t(SolirTextKey.APPROVAL_BIOMETRIC_APPROVE)) }
                }
                Spacer(modifier = Modifier.height(16.dp))
            }
        }
    }
}
