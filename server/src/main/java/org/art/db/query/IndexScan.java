package org.art.db.query;

import java.util.List;

import org.art.db.common.Document;
import org.art.db.common.DocumentSet;
import org.art.db.common.Filter;
import org.art.db.common.Key;
import org.art.db.storage.Metadata;
import org.art.db.storage.TableManager;

public class IndexScan extends Plan {

	private final Filter scan;	

	private final Key key;
	private final List<String> keyFields;
	private final List<String> selectColumns;
	
	public IndexScan(String table, List<Filter> filters, List<String> selectColumns, Filter scan, List<String> keyFields, Key key, Metadata metadata) throws Exception {
		super(table, filters, selectColumns, metadata);
		
		this.scan = scan;
		this.keyFields = keyFields;
		this.selectColumns = selectColumns;
		this.key = key;
		
	}
	
	@Override
	public DocumentSet execute(TableManager engine, long limit, boolean lock) throws Exception {
		List<Key> keys = engine.getAllKeys(scan.getField(), scan.getComparison(), key);
		DocumentSet result = new DocumentSet();
		
		for (Key key : keys) {
			Document doc = new Document();
			Comparable<?>[] parts = key.getKeys();
			
			for (String name : this.selectColumns) {
				int index = this.keyFields.indexOf(name);
				
				doc.put(name, parts[index]);
				
				if (this.matches(key, doc, this.filters)) {
					result.add(this.filterFields(doc));
				}
				
				if (result.size() == limit) {
					break;
				}
			}	
		}
					
		return result;
		
	}

	@Override
	public String toString() {
		return "IndexScan [scan=" + scan + ", keyFields=" + keyFields + ", filters=" + filters + "]";
	}

}
