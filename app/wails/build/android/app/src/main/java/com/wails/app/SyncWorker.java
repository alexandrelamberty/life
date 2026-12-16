package com.wails.app;

import android.content.Context;
import android.content.SharedPreferences;
import android.util.Log;

import androidx.annotation.NonNull;
import androidx.security.crypto.EncryptedSharedPreferences;
import androidx.security.crypto.MasterKey;
import androidx.work.Constraints;
import androidx.work.ExistingPeriodicWorkPolicy;
import androidx.work.NetworkType;
import androidx.work.PeriodicWorkRequest;
import androidx.work.WorkManager;
import androidx.work.Worker;
import androidx.work.WorkerParameters;

import org.json.JSONObject;

import java.util.Map;
import java.util.concurrent.TimeUnit;

/**
 * Syncs Life while the app is closed (decision 0034): a periodic WorkManager
 * job (every 15 minutes, with a network) that loads the Go library and calls
 * nativeBackgroundSync. The Wails bridge needs the activity, so the device
 * tokens are read here, from the encrypted preferences the bridge writes,
 * and handed to Go with the app's files directory.
 */
public class SyncWorker extends Worker {
    private static final String TAG = "LifeSyncWorker";
    private static final String WORK_NAME = "life-sync";
    private static final String TOKEN_PREFIX = "life-token:"; // services.TokenKeyPrefix
    private static final String SHARE_PREFIX = "life-share:"; // services.ShareKeyPrefix: the backup copy's share

    static {
        System.loadLibrary("wails");
    }

    private static native String nativeBackgroundSync(String filesDir, String tokensJson);

    public SyncWorker(@NonNull Context context, @NonNull WorkerParameters params) {
        super(context, params);
    }

    /** Schedules the periodic job; an existing schedule is kept. */
    public static void schedule(Context context) {
        Constraints c = new Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build();
        PeriodicWorkRequest req = new PeriodicWorkRequest.Builder(SyncWorker.class, 15, TimeUnit.MINUTES)
                .setConstraints(c)
                .build();
        WorkManager.getInstance(context.getApplicationContext())
                .enqueueUniquePeriodicWork(WORK_NAME, ExistingPeriodicWorkPolicy.KEEP, req);
    }

    @NonNull
    @Override
    public Result doWork() {
        Context ctx = getApplicationContext();
        JSONObject tokens = new JSONObject();
        try {
            MasterKey key = new MasterKey.Builder(ctx)
                    .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                    .build();
            SharedPreferences prefs = EncryptedSharedPreferences.create(ctx, "wails_secure", key,
                    EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                    EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM);
            for (Map.Entry<String, ?> e : prefs.getAll().entrySet()) {
                if ((e.getKey().startsWith(TOKEN_PREFIX) || e.getKey().startsWith(SHARE_PREFIX))
                        && e.getValue() instanceof String) {
                    tokens.put(e.getKey(), e.getValue());
                }
            }
        } catch (Exception e) {
            Log.e(TAG, "secure storage", e);
        }
        String out = nativeBackgroundSync(ctx.getFilesDir().getAbsolutePath(), tokens.toString());
        Log.i(TAG, out);
        Reminders.planAndWait(ctx); // what the sync brought, and its problems (decision 0093)
        return Result.success(); // a failed sync waits for the next period
    }
}
