package dev.mygo

import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.core.content.FileProvider
import java.io.File
import org.json.JSONObject

class ApkInstallerPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method != "install") {
            reply.failure(PluginFailure("NoMethod", method))
            return
        }
        val file = File(args.optString("path"))
        if (!file.isFile || file.length() == 0L) {
            reply.failure(PluginFailure("InvalidFile", "安装包不存在或为空"))
            return
        }
        val ctx = PluginHost.context
        fun launch() {
            try {
                if (!ctx.packageManager.canRequestPackageInstalls()) {
                    reply.failure(PluginFailure("Denied", "未授予安装未知应用权限"))
                    return
                }
                val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".mygo.files", file)
                ctx.startActivity(Intent(Intent.ACTION_VIEW)
                    .setDataAndType(uri, "application/vnd.android.package-archive")
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK))
                reply.success(JSONObject().put("launched", true))
            } catch (e: Exception) {
                reply.failure(PluginFailure("InstallFailed", e.toString()))
            }
        }
        try {
            if (ctx.packageManager.canRequestPackageInstalls()) {
                launch()
            } else {
                val intent = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:" + ctx.packageName))
                PluginHost.startForResult(intent) { _, _ -> launch() }
            }
        } catch (e: Exception) {
            reply.failure(PluginFailure("SettingsFailed", e.toString()))
        }
    }
}
