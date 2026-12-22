package top.hyper99.hyconsole;
import android.content.*;
import android.appwidget.*;
import android.widget.RemoteViews;
public final class SummaryWidget extends AppWidgetProvider{
 static void refresh(Context c){
  AppWidgetManager am=AppWidgetManager.getInstance(c);
  ComponentName name=new ComponentName(c,SummaryWidget.class);
  RemoteViews rv=new RemoteViews(c.getPackageName(),R.layout.summary);
  int n=Data.prefs(c).getInt("pending",-1);
  long time=Data.prefs(c).getLong("updated",0);
  rv.setTextViewText(R.id.count,n<0?"打开财务中心":"待核 "+n+" 笔 · "+android.text.format.DateFormat.format("MM-dd HH:mm",time));
  rv.setOnClickPendingIntent(R.id.root,Data.open(c));am.updateAppWidget(name,rv);
 }
 @Override public void onUpdate(Context c,AppWidgetManager am,int[] ids){refresh(c);}
}
