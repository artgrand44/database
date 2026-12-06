package org.art.db.client;

import java.io.IOException;

import org.art.db.common.Document;
import org.art.db.common.DocumentSet;
import org.art.db.common.TypedInputStream;

public class ClientInputStream extends TypedInputStream{

	public ClientInputStream(byte[] bytes) {
		super(bytes);
	}

	public Object readObject() throws IOException {
		Object obj = super.readObject();
		
		if (obj instanceof Document doc) {
			doc.readOnly();
		} else if (obj instanceof DocumentSet set) {
			set.readOnly();
		}
		
		return obj;
	}
}
