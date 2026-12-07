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

import java.util.concurrent.TimeUnit;

/**
 * M6 phase A: a WorkManager job that loads the Go library and syncs while no
 * activity is running. The token is read here from the same encrypted
 * preferences the Wails bridge writes, because the bridge needs an activity.
 */
public class SyncWorker extends Worker {
    private static final String TAG = "LifeSyncWorker";
    static final String WORK_NAME = "life-sync";

    static {
        System.loadLibrary("wails");
    }

    private static native String nativeBackgroundSync(String filesDir, String token);

    public SyncWorker(@NonNull Context context, @NonNull WorkerParameters params) {
        super(context, params);
    }

    /** Schedules the periodic job (every 15 minutes, with a network). */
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
        String token = "";
        try {
            MasterKey key = new MasterKey.Builder(ctx)
                    .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                    .build();
            SharedPreferences prefs = EncryptedSharedPreferences.create(ctx, "wails_secure", key,
                    EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                    EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM);
            token = prefs.getString("life-device-token", "");
        } catch (Exception e) {
            Log.e(TAG, "secure storage", e);
        }
        String out = nativeBackgroundSync(ctx.getFilesDir().getAbsolutePath(), token);
        Log.i(TAG, out);
        return Result.success();
    }
}
